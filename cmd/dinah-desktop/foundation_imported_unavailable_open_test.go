package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
)

// A chat that an importer brought over with a provider and no saved history shows its history as unavailable, with the
// plain warning, is in the chat directory, and opening it asks the provider's own program for the saved native session,
// as it did before the import. Every provider is covered, since an importer does not know which ones a person's store
// has. The chat is made through the store's own offline import, with invented data.
func TestAnImportedChatWithUnavailableHistoryOpensItsProviderSession(t *testing.T) {
	// The stand-in for the Devin command that starting a Devin chat requires.
	dir := t.TempDir()
	command := product.CommandProgram
	if runtime.GOOS == "windows" {
		command += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, command), []byte("fixture, never execute"), 0o700); err != nil {
		t.Fatal(err)
	}
	previous := devinSteeringExecutable
	devinSteeringExecutable = func() (string, error) { return filepath.Join(dir, "window"), nil }
	t.Cleanup(func() { devinSteeringExecutable = previous })
	t.Setenv("PATH", t.TempDir())

	for _, provider := range []string{"devin", "claude", "codex", "antigravity", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			a, store, _ := openFoundationDeleteTestApp(t)
			conn := newTestProviderConnection()
			a.runtime.PutProviderLocked(provider, newTestProvider(conn, acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
			t.Cleanup(conn.Close)
			a.sink = func(string, any) {}
			ws := t.TempDir()
			id := provider + ":native-session-1"
			session := foundation.ProviderSession{ID: "invented-attachment-" + provider, ChatID: id, Provider: provider, NativeID: id}
			plan := foundation.OfflineImportPlan{
				ID:         "invented-unavailable-" + provider,
				CapturedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
				Chats: []foundation.OfflineChat{{
					Chat:        foundation.Chat{ID: id, Workspace: ws, Title: "Listed chat", Generation: 1, Head: true, HistoryUnavailable: true, ActiveSessionID: session.ID},
					Attachments: []foundation.OfflineAttachment{{Session: session}},
				}},
			}
			if _, err := store.ImportOffline(t.Context(), plan, func(context.Context) (func(), error) { return func() {}, nil }); err != nil {
				t.Fatalf("import: %v", err)
			}
			if _, err := a.SetWorkspace(ws); err != nil {
				t.Fatal(err)
			}
			// The chat is in the directory, and its display says that its history is unavailable, with the plain warning.
			disp, err := a.ReadChatDisplay(id)
			if err != nil || !disp.HistoryUnavailable || disp.Warning != "The original saved history was unavailable when this chat was imported." {
				t.Fatalf("display = %+v, %v", disp, err)
			}
			inv, err := a.ReadChatDirectory(foundation.DirectoryQuery{})
			found := false
			for _, row := range inv.Chats {
				found = found || row.ID == id || row.ChatID == id
			}
			if err != nil || !found {
				t.Fatalf("directory = %+v, %v", inv, err)
			}
			// Opening it starts the provider on the saved native id.
			before := len(conn.calls.Snapshot())
			if _, err := a.OpenSessionAt(ws, id); err != nil {
				t.Fatalf("open: %v", err)
			}
			opened := false
			for _, call := range conn.calls.Snapshot()[before:] {
				if (call.method == "session/load" || call.method == "session/resume") && strings.Contains(fmt.Sprintf("%+v", call.params), id) {
					opened = true
				}
			}
			if !opened {
				t.Fatalf("the provider was not asked for session %s: %v", id, conn.calls.Snapshot()[before:])
			}
		})
	}
}
