package main

import (
	"slices"
	"testing"

	"studio/internal/sessionhost"
)

func TestStartupChatWorkReadsPendingOwnersWithoutOpeningChats(t *testing.T) {
	a, _ := providerTestApp(t)
	a.queueStore.AppendFile("queued", []sessionhost.StoredPrompt{{ID: "q1", Text: "Invented queued request"}})
	a.queueStore.AppendFile("closed", []sessionhost.StoredPrompt{{ID: "q2", Text: "Invented closed request"}})
	pausedMu.Lock()
	err := writePaused(pausedRecord{Run: "invented-run", Chats: []pausedChat{{Chat: "interrupted"}, {Chat: "closed-interrupted"}}})
	pausedMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got := a.StartupChatWork([]string{"quiet", "queued", "interrupted", "queued", ""}); !slices.Equal(got, []string{"queued", "interrupted"}) {
		t.Fatalf("startup work = %v", got)
	}
	if a.runtime.ConversationCountLocked() != 0 {
		t.Fatal("the query opened a conversation")
	}
	if got, err := a.queueStore.Load("queued"); err != nil || len(got) != 1 || got[0].ID != "q1" {
		t.Fatalf("the query changed the persisted queue: %v, %v", got, err)
	}
	if pageMethods["StartupChatWork"] != pageQuery {
		t.Fatal("startup work must be a page query")
	}
}
