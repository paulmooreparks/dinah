package foundation

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestDisplayReadablePagesAndLazyMergedOutput(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	appendDisplayFixture(t, s, c.ID, "you", "Invented prompt", nil)
	appendDisplayFixture(t, s, c.ID, "thought", "Invented summary", nil)
	appendDisplayFixture(t, s, c.ID, "agent", "First interim", nil)
	var last int64
	var expected strings.Builder
	for i := 0; i < 150; i++ {
		body := fmt.Sprint("Invented output ", i, " α😀")
		if i > 0 {
			expected.WriteByte('\n')
		}
		expected.WriteString(body)
		header := "Invented call\nStatus: in_progress\n\n"
		key := appendDisplayFixture(t, s, c.ID, "tool", header+body, map[string]any{"hostTurn": 1, "toolId": "call", "toolMode": "append", "toolTitle": "Invented call", "toolStatus": "in_progress", "headerBytes": len(header)})
		last = key.Seq
	}
	appendDisplayFixture(t, s, c.ID, "agent", "Second interim", nil)
	last++
	page, err := s.ReadDisplayItems(t.Context(), c.ID, last, 0, 64)
	if err != nil || !page.Complete || len(page.Items) != 5 || page.HasBefore {
		t.Fatal("readable items were displaced", len(page.Items), page, err)
	}
	tool := page.Items[3]
	if tool.Title != "Invented call" || tool.TextBytes != int64(expected.Len()) {
		t.Fatal(tool)
	}
	var got strings.Builder
	var offset int64
	for i := 0; i < 100; i++ {
		part, e := s.ReadDisplayText(t.Context(), tool.MessageKey, last, offset)
		if e != nil {
			t.Fatal(e)
		}
		if len(part.Text) > ChunkBytes || !part.Done && part.Next <= offset {
			t.Fatal("invalid bounded range", part)
		}
		got.WriteString(part.Text)
		offset = part.Next
		if part.Done {
			break
		}
	}
	if got.String() != expected.String() {
		t.Fatalf("lazy output differs: got %d want %d", got.Len(), expected.Len())
	}
	for i := 0; i < 130; i++ {
		appendDisplayFixture(t, s, c.ID, "agent", fmt.Sprint("Readable reply ", i), nil)
		last++
	}
	seen := map[int64]bool{}
	before := int64(0)
	for i := 0; i < 5; i++ {
		page, e := s.ReadDisplayItems(t.Context(), c.ID, last, before, 64)
		if e != nil {
			t.Fatal(e)
		}
		encoded, _ := json.Marshal(page)
		if len(encoded) > 256<<10 || len(page.Items) > 64 {
			t.Fatal("page budget exceeded")
		}
		for _, m := range page.Items {
			if seen[m.Seq] {
				t.Fatal("duplicate item", m.Seq)
			}
			seen[m.Seq] = true
		}
		if !page.HasBefore {
			break
		}
		if page.Before <= 0 || page.Before == before {
			t.Fatal("nonadvancing cursor")
		}
		before = page.Before
	}
	if len(seen) != 135 {
		t.Fatal("readable paging omitted items", len(seen))
	}
}

func TestDisplayFencedSnapshotsAndIncompleteState(t *testing.T) {
	s, c := newTestStore(t)
	for _, text := range []string{"delta", "corrected extra"} {
		mode := "append"
		if text != "delta" {
			mode = "snapshot-correction"
		}
		appendDisplayFixture(t, s, c.ID, "thought", text, map[string]any{"hostTurn": 1, "nativeTurn": "native", "nativeItem": "item", "operation": mode})
	}
	enableTestDisplay(t, s)
	page, err := s.ReadDisplayItems(t.Context(), c.ID, 2, 0, 64)
	if err != nil || page.Complete || !page.Backfilling || !page.HasBefore {
		t.Fatal("unbuilt history claimed complete", page, err)
	}
	finishDisplayBackfill(t, s, c.ID)
	old, err := s.ReadDisplayItems(t.Context(), c.ID, 1, 0, 64)
	if err != nil || len(old.Items) != 1 || old.Items[0].Text != "delta" {
		t.Fatal("segment fence widened", old, err)
	}
	newer, err := s.ReadDisplayItems(t.Context(), c.ID, 2, 0, 64)
	if err != nil || len(newer.Items) != 1 || newer.Items[0].Text != "corrected extra" {
		t.Fatal(newer, err)
	}
	empty, err := s.ReadDisplayItems(t.Context(), c.ID, 0, 0, 64)
	if err != nil || len(empty.Items) != 0 || !empty.Complete {
		t.Fatal("zero fence became unfenced", empty, err)
	}
}

func TestDisplayOlderActiveAppendRewindsContiguousProjection(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	meta := json.RawMessage(`{"hostTurn":1,"nativeTurn":"t","nativeItem":"i","operation":"append"}`)
	key, _, err := s.StartMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "active", Role: "agent", Metadata: meta})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AppendToMessage(t.Context(), key, "text", strings.NewReader("First")); err != nil {
		t.Fatal(err)
	}
	appendDisplayFixture(t, s, c.ID, "agent", " next", map[string]any{"hostTurn": 1, "nativeTurn": "t", "nativeItem": "i", "operation": "append"})
	if err = s.AppendToMessage(t.Context(), key, "text", strings.NewReader(" addition")); err != nil {
		t.Fatal(err)
	}
	var through int64
	if err = s.db.QueryRow(`SELECT through_seq FROM display_state WHERE chat_id=?`, c.ID).Scan(&through); err != nil || through != 1 {
		t.Fatal("older mutation left later derived state exposed", through, err)
	}
	prefix, err := s.ReadDisplayText(t.Context(), key, 2, 0)
	if err != nil || prefix.Text != "First addition" {
		t.Fatal("range reader escaped the contiguous prefix", prefix, err)
	}
	finishDisplayBackfill(t, s, c.ID)
	page, err := s.ReadDisplayItems(t.Context(), c.ID, 2, 0, 64)
	if err != nil || len(page.Items) != 1 || page.Items[0].Text != "First addition next" {
		t.Fatal(page, err)
	}
}

func TestDisplayLargeUnicodeTextStaysRanged(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	body := strings.Repeat("Invented α😀\n", 180000)
	key := appendDisplayFixture(t, s, c.ID, "agent", body, nil)
	page, err := s.ReadDisplayItems(t.Context(), c.ID, key.Seq, 0, 64)
	if err != nil || len(page.Items) != 1 || len(page.Items[0].Text) > 2048 || page.Items[0].TextBytes != int64(len(body)) {
		t.Fatal("large body escaped preview budget", err)
	}
	part, err := s.ReadDisplayText(t.Context(), key, key.Seq, 0)
	if err != nil || len(part.Text) > ChunkBytes || part.Done || part.Next <= 0 {
		t.Fatal(part, err)
	}
	tailAt := int64(len(body) - len("Invented α😀\n"))
	tail, err := s.ReadDisplayText(t.Context(), key, key.Seq, tailAt)
	if err != nil || tail.Text != "Invented α😀\n" || !tail.Done {
		t.Fatal("indexed tail range failed", tail, err)
	}
}
