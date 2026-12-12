package main

import (
	"encoding/json"
	"fmt"
	"testing"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

// TestChatActivityBrowserFixture captures the ordinary directory and bridge
// payloads for the rendered regression. All records live in the test profile.
func TestChatActivityBrowserFixture(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	ctx := t.Context()
	type event struct {
		Name string          `json:"name"`
		Data json.RawMessage `json:"data"`
	}
	events := make([]event, 0)
	a.sink = func(name string, payload any) {
		if name != "agent:session" && name != "agent:update" {
			return
		}
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, event{name, data})
	}
	makeChat := func(id, workspace, title, at, execution string) {
		t.Helper()
		row, err := store.CreateChat(ctx, foundation.Chat{ID: id, Workspace: workspace, Title: title, UpdatedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		if execution == "" {
			return
		}
		attachment := id + "-attachment"
		if err := store.AttachSession(ctx, foundation.ProviderSession{ID: attachment, ChatID: row.ID, Provider: "codex", NativeID: id + "-native"}); err != nil {
			t.Fatal(err)
		}
		s := newSessionState(&sessionSeed{ID: id, Provider: "codex", Cwd: workspace, Title: title, UpdatedAt: row.UpdatedAt, ProviderSessionID: attachment}, sessionInitial{Open: true})
		s.SetState(&sessionhost.ChatState{Life: "open", Exec: &sessionhost.ChatExec{State: execution}}, nil)
		a.runtime.PutConversationLocked(id, s)
		a.transcriptCapture().Initialize(s, false)
	}
	const alpha, beta = "C:/Alpha", "C:/Beta"
	makeChat("closed-new", alpha, "Project closed", "2026-11-06T00:00:00Z", "")
	makeChat("waiting", alpha, "Project waiting", "2026-11-05T00:00:00Z", "waiting")
	makeChat("working", alpha, "Project working", "2026-11-04T00:00:00Z", "working")
	makeChat("tie-b", alpha, "Project tie B", "2026-11-03T00:00:00Z", "")
	makeChat("tie-a", alpha, "Project tie A", "2026-11-03T00:00:00Z", "")
	makeChat("old", alpha, "Project older", "2026-11-02T00:00:00Z", "idle")
	makeChat("other-workspace", beta, "Project elsewhere", "2026-11-09T00:00:00Z", "")
	makeChat("other-title", alpha, "Unrelated older title", "2026-11-08T00:00:00Z", "")
	for i := range 24 {
		makeChat(fmt.Sprintf("filler-%02d", i), alpha, fmt.Sprintf("Project filler %02d", i), "2026-11-01T00:00:00Z", "")
	}
	read := func(workspace, filter string) SavedChatInventory {
		t.Helper()
		page, err := a.ReadChatDirectory(foundation.DirectoryQuery{Workspace: workspace, Filter: filter})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	before := read(alpha, "Project")
	initial := read(alpha, "")
	all := read("", "Project")
	type activity struct {
		ID        string             `json:"id"`
		Directory SavedChatInventory `json:"directory"`
		Canonical string             `json:"canonical"`
		Events    []event            `json:"events"`
	}
	var changes []activity
	for i, id := range []string{"working", "waiting", "old", "working", "waiting", "old"} {
		events = nil
		update := json.RawMessage(fmt.Sprintf(`{"sessionUpdate":"tool_call","toolCallId":"invented-%d","title":"Invented activity","status":"pending"}`, i))
		logged := a.transcriptCapture().RecordUpdateLogged(a.session(id), update, true)
		if logged == nil {
			t.Fatal("capture did not produce a history update")
		}
		logged.Emit(a.emit)
		directory := read(alpha, "Project")
		canonical, err := store.Chat(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if canonical.UpdatedAt <= "2026-11-06T00:00:00Z" || directory.Chats[0].ID != id {
			t.Fatalf("append failed to advance stored directory order: %s %q, first %s", id, canonical.UpdatedAt, directory.Chats[0].ID)
		}
		changes = append(changes, activity{id, directory, canonical.UpdatedAt, events})
	}
	payload, err := json.Marshal(map[string]any{"before": before, "initial": initial, "all": all, "changes": changes})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("CHAT_ACTIVITY_FIXTURE %s\n", payload)
}
