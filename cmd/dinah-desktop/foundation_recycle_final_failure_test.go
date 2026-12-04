package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/bus"
	"studio/internal/foundation"
)

func TestClosedFoundationFinalizationRetriesLocalFailureWithoutNativeReplay(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	workspace := t.TempDir()
	chat, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: workspace, Title: "Invented retry"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(t.Context(), foundation.ProviderSession{ID: "invented-retry-copy", ChatID: chat.ID, Provider: "codex", NativeID: "invented-retry-native"}); err != nil {
		t.Fatal(err)
	}
	if err = a.busHost().With(func(b *bus.Bus) error {
		_, e := b.RegisterSession(t.Context(), chat.ID, workspace, chat.Title)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	a.chatCleanupMu.Lock()
	err = a.stageClosedFoundationRecycle(chat.ID)
	a.chatCleanupMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	blocked := a.chatLogs().Path(chat.ID)
	if err = os.MkdirAll(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(blocked, "invented-blocker.txt")
	if err = os.WriteFile(child, []byte("Invented local-erasure failure"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	a.chatCleanupHooks.DeleteProvider = func(context.Context, string, string) (bool, error) { calls++; return true, nil }
	a.chatCleanupMu.Lock()
	_, err = a.finalizeClosedFoundationRecycle(chat.ID, foundation.RecycleDeleteNow)
	a.chatCleanupMu.Unlock()
	if err == nil || calls != 1 {
		t.Fatal("local erasure failure was hidden", err, calls)
	}
	entry, err := store.RecycleEntry(t.Context(), chat.ID)
	if err != nil || entry.Phase != "finalizing" {
		t.Fatal(entry, err)
	}
	copies, err := store.RecycleAttachments(t.Context(), chat.ID, entry.Token, "", 32)
	if err != nil || len(copies) != 1 || copies[0].NativeResult == nil || copies[0].NativeResult.CopyRemains {
		t.Fatal("native outcome did not survive local failure", copies, err)
	}
	if err = os.Remove(child); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	a.chatCleanupMu.Lock()
	result, err := a.finalizeClosedFoundationRecycle(chat.ID, foundation.RecycleDeleteNow)
	a.chatCleanupMu.Unlock()
	if err != nil || !result.OK || calls != 1 {
		t.Fatal("native deletion was replayed after recorded success", result, err, calls)
	}
}
