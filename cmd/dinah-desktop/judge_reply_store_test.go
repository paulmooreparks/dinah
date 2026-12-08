package main

import (
	"context"
	"strings"
	"testing"

	"studio/internal/foundation"
)

// A reply is suggested for a chat whose conversation is only in the chat store.
// From 3 December 2026 the suggestion read the conversations folder, which is
// not written once chats are in the store, so no reply was suggested for any
// chat and nothing said why.
func TestAReplyIsSuggestedForAChatInTheChatStore(t *testing.T) {
	a, _ := calibrationApp(t)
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
	choose(t, a, func(s *JudgementSettings) { s.Model = "tiny:4b" })
	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	for _, m := range []struct{ role, text string }{{"you", "Rename the entry."}, {"agent", "Done.\n\nShall I rename the pinned one too?"}} {
		key, err := store.AppendMessage(ctx, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: m.role, Text: strings.NewReader(m.text)})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.CompleteMessage(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	set, err := a.judges()
	if err != nil {
		t.Fatal(err)
	}
	set.SetJudge(&answering{`{"reply":"Yes, rename the pinned one too."}`}, "test", "tokens")
	got, err := a.SuggestReply(info.ID)
	if err != nil || got.Text != "Yes, rename the pinned one too." {
		t.Fatalf("no reply was suggested for a chat in the chat store: %+v %v", got, err)
	}
	rec, err := set.Store().Get(got.Call)
	if err != nil || rec.Input != `{"you":"Rename the entry.","agent":"Done.\n\nShall I rename the pinned one too?"}` {
		t.Fatalf("the judge was shown %q (%v)", rec.Input, err)
	}
}
