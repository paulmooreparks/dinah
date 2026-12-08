package main

import (
	"context"
	"io"
	"testing"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

// A team role whose chat was continued into a new record, as a program switch
// continues one, is read from the live record its bus identity now names, so
// Prepare offers its program and model. On 8 December 2026 Select Roles
// refused such a role as having no single saved program setting, because the
// role was looked up as though its bus identity were its chat's ID, which it
// stops being after the first continuation.
func TestPreparationReadsAContinuedRolesLiveChat(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	workspace := t.TempDir()
	if _, err := a.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	lead, err := a.CreateNamedChat(workspace, "codex", "", "Invented Switched Lead")
	if err != nil {
		t.Fatal(err)
	}
	source := a.session(lead.ID)
	chat, err := store.Chat(t.Context(), lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	host := foundation.SwitchHost{
		EndTurn: func(context.Context, foundation.Chat, bool) (func(), error) { return func() {}, nil },
		WriteExport: func(_ context.Context, _ foundation.Chat, _ int64, w io.Writer) error {
			_, err := io.WriteString(w, "Invented history")
			return err
		},
		Allocate: func(_ context.Context, target foundation.SwitchTarget) (foundation.ProviderSession, error) {
			return foundation.ProviderSession{ID: foundation.NewID(), ChatID: target.Chat.ID, Provider: target.Provider, NativeID: "invented-continued-native"}, nil
		},
		Activated: func(current foundation.SwitchAttachment) {
			source.LeaveBus()
			source.SetSuperseded(true)
			source.Close()
			live := sessionhost.NewConversation(sessionhost.Identity{ID: current.Chat.ID, Cwd: current.Chat.Workspace, Provider: current.Session.Provider, NativeID: current.Session.NativeID, ProviderSessionID: current.Session.ID, Title: current.Chat.Title}, sessionhost.InitialActivity{Open: true}, false, false)
			a.mu.Lock()
			a.runtime.PutConversationLocked(live.ID(), live)
			a.mu.Unlock()
			a.busCoordinator().JoinBus(live, a.busSessionID(live.ID()))
		},
		Send: func(context.Context, foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
			return foundation.SwitchSendAccepted, nil
		},
	}
	result, err := store.ContinueWorkspace(t.Context(), foundation.WorkspaceContinuationRequest{ChatID: lead.ID, Workspace: t.TempDir(), ExpectedGeneration: chat.Generation, ExpectedThrough: 0}, host)
	if err != nil {
		t.Fatal(err)
	}
	if live := result.Attachment.Chat.ID; live == lead.ID || a.chatOfBus(lead.ID) != live {
		t.Fatalf("the continuation did not give the bus identity a new live chat")
	}
	a.mu.Lock()
	provider, _, _, resolved := a.preparationRoleSettings(lead.ID)
	a.mu.Unlock()
	if !resolved || provider != "codex" {
		t.Fatalf("the continued role's settings are %q, resolved %v; want its live chat's program", provider, resolved)
	}
}
