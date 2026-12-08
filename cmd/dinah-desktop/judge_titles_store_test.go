package main

import (
	"context"
	"testing"
	"time"

	"studio/internal/foundation"
)

// storeTitleApp is the judged-title test window with Dinah's chat store.
func storeTitleApp(t *testing.T) (*App, chan map[string]any, *foundation.Store) {
	t.Helper()
	a, turns := titleApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store
	return a, turns, store
}

// With the chat store, the first message of a chat the person has not named
// is judged, and the judged title becomes the chat's title in the store; a
// chat the person named keeps its name and is not judged. From 3 December 2026
// no chat in the store was judged at all (Paul, 9 December 2026).
func TestAStoredChatsFirstMessageIsTitledByTheJudge(t *testing.T) {
	a, turns, store := storeTitleApp(t)
	choose(t, a, func(s *JudgementSettings) { s.Model = "tiny:4b" })
	id := titled(t, a, turns, "Please tag the parser release\nand tell Docs.")
	waitFor(t, "the judged title in the store", func() bool {
		chat, err := store.Chat(context.Background(), id)
		return err == nil && chat.Title == "Judged line"
	})
	if rows, _ := a.JudgementRecords(JudgementFilter{Kind: "chat-title", EffectID: id}); len(rows.Records) != 1 || rows.Records[0].Used != "judge" {
		t.Fatalf("records %+v", rows.Records)
	}

	named, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RenameSession(named.ID, "My own name"); err != nil {
		t.Fatal(err)
	}
	if err := a.Send(named.ID, "Please tag the parser release", nil, nil); err != nil {
		t.Fatal(err)
	}
	waitTurn(t, turns)
	time.Sleep(200 * time.Millisecond)
	if rows, _ := a.JudgementRecords(JudgementFilter{Kind: "chat-title", EffectID: named.ID}); len(rows.Records) != 0 {
		t.Fatalf("a chat the person named was judged: %+v", rows.Records)
	}
	if chat, err := store.Chat(context.Background(), named.ID); err != nil || chat.Title != "My own name" {
		t.Fatalf("the person's name became %q (%v)", chat.Title, err)
	}
}
