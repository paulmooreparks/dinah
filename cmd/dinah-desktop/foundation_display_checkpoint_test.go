package main

import (
	"strings"
	"testing"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestFoundationIncompleteProjectionDoesNotClaimLiveCoverage(t *testing.T) {
	ctx, root := t.Context(), t.TempDir()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "lagging", Workspace: root, Title: "Invented lagging projection"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "attachment", ChatID: chat.ID, Provider: "codex", NativeID: "invented"}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.AppendMessage(ctx, foundation.MessageInput{ChatID: chat.ID, SessionID: "attachment", EventID: "reply", Role: "agent", Text: strings.NewReader("Invented visible output")}); err != nil {
		t.Fatal(err)
	}
	a := &App{foundation: store}
	t.Cleanup(a.closeChatStates)
	s := newSessionState(&sessionSeed{ID: chat.ID})
	a.runtime.PutConversationLocked(chat.ID, s)
	sessionhost.AppendChat(s, sessionhost.EventUpdate, map[string]any{"sessionId": chat.ID, "update": map[string]string{"sessionUpdate": "foundation_changed"}})
	page, err := a.ReadChatDisplay(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if page.Complete || !page.Backfilling {
		t.Fatal("fixture must have a pending projection", page)
	}
	if page.StreamGen != "" || page.StreamThrough != 0 {
		t.Fatalf("incomplete projection claimed live coverage: %q %d", page.StreamGen, page.StreamThrough)
	}
}
