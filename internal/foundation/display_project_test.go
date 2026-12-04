package foundation

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestDisplayLateTypedToolIdentityRekeysOnlyDerivedItem(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "typed-tool", Role: "tool", Metadata: json.RawMessage(`{"hostTurn":1}`), Text: strings.NewReader("Invented call\nStatus: completed\n\nResult"), Content: map[string]io.Reader{"tool_id": strings.NewReader("late-id")}})
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.ReadDisplayItems(t.Context(), c.ID, key.Seq, 0, 64)
	if err != nil || !page.Complete || page.Warning != "" || len(page.Items) != 1 || page.Items[0].ToolID != "late-id" || page.Items[0].Seq != key.Seq {
		t.Fatal("typed identity discovery broke raw/display admission", page, err)
	}
}

func enableTestDisplay(t *testing.T, s *Store) {
	t.Helper()
	tx, err := s.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = initializeDisplaySchema(t.Context(), tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s.display.enabled.Store(true)
}
func appendDisplayFixture(t *testing.T, s *Store, chat, role, text string, meta map[string]any) MessageKey {
	t.Helper()
	encoded, _ := json.Marshal(meta)
	key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: chat, SessionID: "session-one", EventID: NewID(), Role: role, Metadata: encoded, Text: strings.NewReader(text)})
	if err != nil {
		t.Fatal(err)
	}
	return key
}
func finishDisplayBackfill(t *testing.T, s *Store, chat string) {
	t.Helper()
	for i := 0; i < 1000; i++ {
		batch, err := s.BackfillDisplayBatch(t.Context(), chat)
		if err != nil {
			t.Fatal(err)
		}
		if batch.Rows > 8 {
			t.Fatal("unbounded batch")
		}
		if batch.Error != "" {
			t.Fatal(batch.Error)
		}
		if !batch.More {
			return
		}
	}
	t.Fatal("backfill did not finish")
}

func TestDisplayBackfillWatermarkAndToolSnapshots(t *testing.T) {
	s, c := newTestStore(t)
	appendDisplayFixture(t, s, c.ID, "you", "Invented prompt", nil)
	appendDisplayFixture(t, s, c.ID, "thought", "Invented reasoning", nil)
	appendDisplayFixture(t, s, c.ID, "agent", "Invented interim reply", nil)
	for i := 0; i < 100; i++ {
		status, mode := "in_progress", "append"
		if i == 99 {
			status, mode = "completed", "snapshot"
		}
		header := "Invented call\nStatus: " + status + "\n\n"
		appendDisplayFixture(t, s, c.ID, "tool", header+fmt.Sprint("output", i), map[string]any{"hostTurn": 1, "toolId": "one", "toolTitle": "Invented call", "toolStatus": status, "toolMode": mode, "headerBytes": len(header)})
	}
	enableTestDisplay(t, s)
	appendDisplayFixture(t, s, c.ID, "agent", "Newest reply", nil)
	var through int64
	if err := s.db.QueryRow(`SELECT through_seq FROM display_state WHERE chat_id=?`, c.ID).Scan(&through); err != nil || through != 0 {
		t.Fatal("live append crossed unprojected history", through, err)
	}
	first, err := s.BackfillDisplayBatch(t.Context(), c.ID)
	if err != nil || first.Through != 8 || !first.More {
		t.Fatal(first, err)
	}
	finishDisplayBackfill(t, s, c.ID)
	var count int
	if err = s.db.QueryRow(`SELECT count(*) FROM display_items WHERE chat_id=?`, c.ID).Scan(&count); err != nil || count != 5 {
		t.Fatal("raw tool updates crowded out readable items", count, err)
	}
	v, err := scanDisplayVersion(s.db.QueryRow(`SELECT `+displayVersionColumns+` FROM display_versions WHERE chat_id=? AND role='tool' ORDER BY source_seq DESC LIMIT 1`, c.ID))
	if err != nil || v.Status != "completed" || v.Bytes != 8 || !v.Terminal {
		t.Fatal(v, err)
	}
	lateHeader := "Invented call\nStatus: in_progress\n\n"
	appendDisplayFixture(t, s, c.ID, "tool", lateHeader+"late delta", map[string]any{"hostTurn": 1, "toolId": "one", "toolStatus": "in_progress", "toolMode": "append", "headerBytes": len(lateHeader)})
	late, err := scanDisplayVersion(s.db.QueryRow(`SELECT `+displayVersionColumns+` FROM display_versions WHERE chat_id=? AND role='tool' ORDER BY source_seq DESC LIMIT 1`, c.ID))
	if err != nil || late.Status != "completed" || late.Bytes != v.Bytes || late.Include {
		t.Fatal("late delta replaced a terminal snapshot", late, err)
	}
	batch, err := s.BackfillDisplayBatch(t.Context(), c.ID)
	if err != nil || batch.Rows != 0 || batch.More {
		t.Fatal("committed backfill was not idempotent", batch, err)
	}
	raw, err := s.ReadMessages(t.Context(), c.ID, 0, 64)
	if err != nil || len(raw.Messages) != 64 || !raw.HasBefore {
		t.Fatal("raw evidence changed", err)
	}
}

func TestDisplayNativeCorrectionsAndUnattributedFallback(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	for _, part := range []struct{ item, mode, text string }{{"a", "append", "First"}, {"b", "append", "First"}, {"a", "snapshot-correction", "Corrected plus extra"}, {"a", "snapshot-correction", ""}, {"", "append", "Unattributed"}} {
		appendDisplayFixture(t, s, c.ID, "thought", part.text, map[string]any{"hostTurn": json.RawMessage(`18446744073709551615`), "nativeTurn": "turn", "nativeItem": part.item, "operation": part.mode})
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM display_items WHERE chat_id=?`, c.ID).Scan(&count); err != nil || count != 3 {
		t.Fatal(count, err)
	}
	var bytes int64
	if err := s.db.QueryRow(`SELECT text_bytes FROM display_versions WHERE chat_id=? AND source_seq=4`, c.ID).Scan(&bytes); err != nil || bytes != 0 {
		t.Fatal("empty correction failed to clear its own item", bytes, err)
	}
}

func TestDisplayProjectionFailureKeepsRawAndIsolatesChat(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	if _, err := s.db.Exec(`CREATE TRIGGER fail_display BEFORE INSERT ON display_versions WHEN NEW.chat_id='` + c.ID + `' BEGIN SELECT RAISE(FAIL,'invented projection fault'); END`); err != nil {
		t.Fatal(err)
	}
	key := appendDisplayFixture(t, s, c.ID, "agent", "Raw evidence survives", nil)
	var through int64
	var failure string
	if err := s.db.QueryRow(`SELECT through_seq,error FROM display_state WHERE chat_id=?`, c.ID).Scan(&through, &failure); err != nil || through != 0 || failure == "" {
		t.Fatal(through, failure, err)
	}
	text, err := s.ReadText(context.Background(), key, "text", 0)
	if err != nil || text.Text != "Raw evidence survives" {
		t.Fatal(text, err)
	}
	other, err := s.CreateChat(t.Context(), Chat{Workspace: c.Workspace, Title: "Other invented chat"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AttachSession(t.Context(), ProviderSession{ID: "other", ChatID: other.ID, Provider: "fixture", NativeID: "other"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AppendMessage(t.Context(), MessageInput{ChatID: other.ID, SessionID: "other", EventID: "one", Role: "agent", Text: strings.NewReader("Other readable reply")}); err != nil {
		t.Fatal(err)
	}
	if err = s.db.QueryRow(`SELECT through_seq,error FROM display_state WHERE chat_id=?`, other.ID).Scan(&through, &failure); err != nil || through != 1 || failure != "" {
		t.Fatal("one chat failure blocked another", through, failure, err)
	}
	if _, err = s.db.Exec(`DROP TRIGGER fail_display`); err != nil {
		t.Fatal(err)
	}
	if err = s.RetryDisplayRebuild(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	finishDisplayBackfill(t, s, c.ID)
	page, err := s.ReadDisplayItems(t.Context(), c.ID, key.Seq, 0, 64)
	if err != nil || !page.Complete || len(page.Items) != 1 || page.Items[0].Text != "Raw evidence survives" {
		t.Fatal("retry failed to recover the preserved raw suffix", page, err)
	}
}
