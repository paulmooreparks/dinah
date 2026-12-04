package foundation

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDisplayHistoryOriginalKeysAndFencedPages(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	enableTestDisplay(t, s)
	for _, c := range chats {
		finishDisplayBackfill(t, s, c.ID)
	}
	destination := chats[2].ID
	page, err := s.ReadDisplayHistory(t.Context(), destination, "", 2)
	if err != nil || !page.Complete || !page.HasBefore || len(page.Items) != 2 {
		t.Fatal(page, err)
	}
	if page.Items[0].ChatID != chats[1].ID || page.Items[1].ChatID != destination {
		t.Fatal("original source keys lost", page.Items)
	}
	// Later destination writes cannot widen the old cursor's snapshot.
	_, err = s.AppendMessage(t.Context(), MessageInput{ChatID: destination, SessionID: chats[2].ActiveSessionID, EventID: NewID(), Role: "agent", Text: strings.NewReader("Later invented reply")})
	if err != nil {
		t.Fatal(err)
	}
	older, err := s.ReadDisplayHistory(t.Context(), destination, page.Before, 2)
	if err != nil || len(older.Items) != 1 || older.Items[0].ChatID != chats[0].ID || older.HasBefore {
		t.Fatal(older, err)
	}
	item := older.Items[0]
	part, err := s.ReadDisplayHistoryText(t.Context(), destination, item.MessageKey, item.Fence, 0)
	if err != nil || !part.Done || part.Text != item.Text {
		t.Fatal(part, err)
	}
	if _, err = s.ReadDisplayHistoryText(t.Context(), destination, item.MessageKey, item.Fence+1, 0); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("widened ancestor fence accepted", err)
	}
	if err = s.DeleteChat(t.Context(), chats[0].ID, 1); err != nil {
		t.Fatal(err)
	}
	retained, err := s.ReadDisplayHistory(t.Context(), destination, page.Before, 2)
	if err != nil || len(retained.Items) != 1 || retained.Items[0].ChatID != chats[0].ID {
		t.Fatal("hidden retained source lost", retained, err)
	}
	if _, err = s.ReadDisplayHistory(t.Context(), chats[0].ID, "", 2); err == nil {
		t.Fatal("hidden source opened as destination")
	}
	var cursor displayHistoryCursor
	body, _ := base64.RawURLEncoding.DecodeString(page.Before)
	if err = json.Unmarshal(body, &cursor); err != nil {
		t.Fatal(err)
	}
	cursor.Fence++
	body, _ = json.Marshal(cursor)
	if _, err = s.ReadDisplayHistory(t.Context(), destination, base64.RawURLEncoding.EncodeToString(body), 2); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("stale segment fence accepted", err)
	}
}

func TestDisplayHistoryPropagatesAncestorReconstruction(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	enableTestDisplay(t, s)
	finishDisplayBackfill(t, s, chats[2].ID)
	page, err := s.ReadDisplayHistory(t.Context(), chats[2].ID, "", 1)
	if err != nil || page.Complete || !page.Backfilling || !page.HasBefore || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	if _, err = s.db.ExecContext(t.Context(), `UPDATE display_state SET error='Invented projection failure' WHERE chat_id=?`, chats[0].ID); err != nil {
		t.Fatal(err)
	}
	page, err = s.ReadDisplayHistory(t.Context(), chats[2].ID, "", 1)
	if err != nil || page.Complete || page.Warning != "Invented projection failure" {
		t.Fatal(page, err)
	}
	for _, c := range chats {
		if c.ID != chats[0].ID {
			finishDisplayBackfill(t, s, c.ID)
		}
	}
	if _, err = s.ReadDisplayHistory(t.Context(), chats[2].ID, "not a cursor", 2); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestDisplayHistoryEmptyDestinationSnapshotStaysEmpty(t *testing.T) {
	s, source, host, _, request := workspaceFixture(t)
	key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: source.ID, SessionID: source.ActiveSessionID, EventID: NewID(), Role: "agent", Text: strings.NewReader("Second ancestor reply")})
	if err != nil {
		t.Fatal(err)
	}
	request.ExpectedThrough = key.Seq
	result, err := s.ContinueWorkspace(t.Context(), request, host)
	if err != nil {
		t.Fatal(err)
	}
	destination := result.Attachment.Chat.ID
	enableTestDisplay(t, s)
	finishDisplayBackfill(t, s, source.ID)
	page, err := s.ReadDisplayHistory(t.Context(), destination, "", 1)
	if err != nil || !page.Complete || !page.HasBefore || len(page.Items) != 1 || page.Items[0].Text != "Second ancestor reply" {
		t.Fatal(page, err)
	}
	_, err = s.AppendMessage(t.Context(), MessageInput{ChatID: destination, SessionID: result.Attachment.Session.ID, EventID: NewID(), Role: "agent", Text: strings.NewReader("New destination reply")})
	if err != nil {
		t.Fatal(err)
	}
	older, err := s.ReadDisplayHistory(t.Context(), destination, page.Before, 1)
	if err != nil || len(older.Items) != 1 || older.Items[0].ChatID != source.ID || older.HasBefore {
		t.Fatal(older, err)
	}
}
