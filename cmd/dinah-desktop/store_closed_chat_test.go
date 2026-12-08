package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/taskhost"
)

// closedStoreChat makes a chat in the chat store with two messages and a tool
// row, then closes it, so the window holds nothing of it but the store's
// record. The window has no saved option list for any program.
func closedStoreChat(t *testing.T) (*App, *foundation.Store, string, string) {
	t.Helper()
	return closedStoreChatIn(t, t.TempDir())
}

// closedStoreChatIn is closedStoreChat in a workspace the caller chose.
func closedStoreChatIn(t *testing.T, workspace string) (*App, *foundation.Store, string, string) {
	t.Helper()
	a, store, _ := openFoundationDeleteTestApp(t)
	if _, err := a.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	info, err := a.CreateNamedChat(workspace, "codex", "", "Invented Closed Chat")
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	ctx := context.Background()
	for _, m := range []struct{ role, text string }{{"you", "An invented question."}, {"tool", "An invented tool row."}, {"agent", "An invented answer."}} {
		key, err := store.AppendMessage(ctx, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: m.role, Text: strings.NewReader(m.text)})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.CompleteMessage(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	a.mu.Lock()
	a.runtime.RemoveConversationLocked(info.ID)
	a.settings.Catalog = nil
	a.settings.ProviderCatalogs = nil
	a.mu.Unlock()
	return a, store, info.ID, workspace
}

// The cleanup list counts a closed chat's messages from the chat store. From
// 3 December 2026 it counted only chats with a file in the conversations
// folder, so a chat in the store showed no count.
func TestTheCleanupListCountsAStoredChatsMessages(t *testing.T) {
	a, _, id, _ := closedStoreChat(t)
	if count, known := a.savedMessageCount(id); !known || count != 2 {
		t.Fatalf("a stored chat's messages counted %d (known %v), want 2", count, known)
	}
}

// A task can be aimed at a closed chat in the chat store: its workspace and
// program are read from the store. From 3 December 2026 such a task was
// refused as ambiguous, because they were read from the conversations folder.
func TestATaskCanTargetAClosedStoredChat(t *testing.T) {
	a, _, id, workspace := closedStoreChat(t)
	a.mu.Lock()
	a.settings.WorkspaceRecords = append(a.settings.WorkspaceRecords, WorkspaceRecord{ID: "invented-task-workspace", ExecutionPath: workspace, PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Path: workspace}}})
	a.mu.Unlock()
	_, err := a.taskTargetRevision(context.Background(), taskhost.Scope{Workspace: "invented-task-workspace"}, taskhost.Permit{Kind: "OpenChat", Target: id, Program: "codex"})
	if err != nil {
		t.Fatalf("a task aimed at a closed stored chat was refused: %v", err)
	}
}

// A team role whose chat is closed gets its model from the chat store when the
// program's option list was never saved. Prepare made starters whose roles
// had no model, though each chat had one saved.
func TestAClosedRolesModelComesFromTheStore(t *testing.T) {
	a, store, id, _ := closedStoreChat(t)
	chat, err := store.Chat(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	session, err := store.Session(context.Background(), chat.ActiveSessionID)
	if err != nil || session.Model == "" {
		t.Fatalf("the fixture's session has no saved model: %+v %v", session, err)
	}
	busID := a.knownBusID(id)
	a.mu.Lock()
	provider, model, _, resolved := a.preparationRoleSettings(busID)
	a.mu.Unlock()
	if !resolved || provider != "codex" || model != session.Model {
		t.Fatalf("the closed role's settings are %q %q resolved %v; want codex and %q", provider, model, resolved, session.Model)
	}
}

// The stored model is used even when the program's option list is saved and
// says otherwise, since the store records the model the chat has. A failing
// case on 8 December 2026 had the list saved and still lost the model.
func TestAClosedRolesStoredModelWinsOverASavedList(t *testing.T) {
	a, store, id, _ := closedStoreChat(t)
	chat, err := store.Chat(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	session, err := store.Session(context.Background(), chat.ActiveSessionID)
	if err != nil || session.Model == "" {
		t.Fatalf("the fixture's session has no saved model: %+v %v", session, err)
	}
	busID := a.knownBusID(id)
	a.mu.Lock()
	a.settings.Catalog = []acp.ConfigOption{{ID: "model", Name: "Model", Category: "model", Type: "select", CurrentValue: json.RawMessage(`"invented-other"`), Options: json.RawMessage(`[{"value":"invented-other","name":"Other"}]`)}}
	a.settings.ProviderCatalogs = map[string][]acp.ConfigOption{"codex": a.settings.Catalog}
	provider, model, _, resolved := a.preparationRoleSettings(busID)
	a.mu.Unlock()
	if !resolved || provider != "codex" || model != session.Model {
		t.Fatalf("with a saved list the closed role's model is %q (resolved %v), want the stored %q", model, resolved, session.Model)
	}
}
