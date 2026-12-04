package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/rotlog"
	"studio/internal/sessionhost"
)

func TestClosedFoundationFinalizationNativePoliciesAndOwnedFiles(t *testing.T) {
	for _, policy := range []string{"supported", "unsupported", "failed"} {
		t.Run(policy, func(t *testing.T) {
			a, store, _ := openFoundationDeleteTestApp(t)
			workspace := t.TempDir()
			chat, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: workspace, Title: "Invented finalization"})
			if err != nil {
				t.Fatal(err)
			}
			if err = store.AttachSession(t.Context(), foundation.ProviderSession{ID: "invented-copy", ChatID: chat.ID, Provider: "codex", NativeID: "invented-owned-native"}); err != nil {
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
			if err = a.SaveUIState(UIState{Version: 1, Values: map[string]json.RawMessage{"dinah-draft:chat:" + chat.ID: json.RawMessage(`"selected draft"`), "document-draft:unrelated": json.RawMessage(`"keep document"`)}}); err != nil {
				t.Fatal(err)
			}
			a.queueStore.Submit(chat.ID, []sessionhost.StoredPrompt{{ID: "invented-prompt", Text: "Invented local queue"}})
			a.queueStore.Flush()
			book := a.chatLogs()
			if err = os.MkdirAll(filepath.Dir(book.Path(chat.ID)), 0700); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 3; i++ {
				if err = os.WriteFile(rotlog.Rotated(book.Path(chat.ID), i), []byte("Invented selected log"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			otherLog := book.Path("unrelated-log-owner")
			if err = os.WriteFile(otherLog, []byte("Keep unrelated log"), 0600); err != nil {
				t.Fatal(err)
			}
			calls, nativePresent := 0, true
			a.chatCleanupHooks.DeleteProvider = func(_ context.Context, provider, native string) (bool, error) {
				calls++
				if provider != "codex" || native != "invented-owned-native" {
					t.Fatal(provider, native)
				}
				entry, e := store.RecycleEntry(t.Context(), chat.ID)
				if e != nil || entry.Phase != "finalizing" {
					t.Fatal("native call preceded finalization reservation", entry, e)
				}
				if policy == "unsupported" {
					return false, nil
				}
				if policy == "failed" {
					return true, errors.New(strings.Repeat("Invented deletion failure. ", 100))
				}
				nativePresent = false
				return true, nil
			}
			a.chatCleanupMu.Lock()
			result, err := a.finalizeClosedFoundationRecycle(chat.ID, foundation.RecycleDeleteNow)
			a.chatCleanupMu.Unlock()
			if err != nil || !result.OK || calls != 1 || result.ProviderCopyRemains != (policy != "supported") || nativePresent != (policy != "supported") {
				t.Fatal(result, err, calls, nativePresent)
			}
			if policy == "failed" && !strings.Contains(result.ProgramCopies[0].Reason, "(truncated)") {
				t.Fatal("oversized provider error did not survive bounded result storage", result)
			}
			if removed, e := store.ChatTombstoned(t.Context(), chat.ID); e != nil || !removed {
				t.Fatal(removed, e)
			}
			for i := 0; i < 3; i++ {
				if _, e := os.Stat(rotlog.Rotated(book.Path(chat.ID), i)); !errors.Is(e, os.ErrNotExist) {
					t.Fatal("selected log rotation remains", i, e)
				}
			}
			if data, e := os.ReadFile(otherLog); e != nil || string(data) != "Keep unrelated log" {
				t.Fatal(string(data), e)
			}
			if queue, e := a.queueStore.Load(chat.ID); e != nil || len(queue) != 0 {
				t.Fatal(queue, e)
			}
			ui, e := a.ReadUIState()
			if e != nil || ui.Values["dinah-draft:chat:"+chat.ID] != nil || compactJSON(ui.Values["document-draft:unrelated"]) != `"keep document"` {
				t.Fatal(ui, e)
			}
		})
	}
}
