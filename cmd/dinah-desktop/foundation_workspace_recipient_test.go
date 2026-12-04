package main

import (
	"context"
	"io"
	"testing"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestFoundationWorkspaceRecipientKeepsTeamAndExecutionRoute(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	workspace := t.TempDir()
	if _, err := a.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	lead, err := a.CreateNamedChat(workspace, "codex", "", "Invented Moving Lead")
	if err != nil {
		t.Fatal(err)
	}
	member, err := a.CreateNamedChat(workspace, "codex", "", "Invented Member")
	if err != nil {
		t.Fatal(err)
	}
	group, err := a.SetTeamLead(member.ID, lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	source := a.session(lead.ID)
	chat, err := store.Chat(t.Context(), lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	destinationWorkspace := t.TempDir()
	host := foundation.SwitchHost{
		EndTurn: func(context.Context, foundation.Chat, bool) (func(), error) { return func() {}, nil },
		WriteExport: func(_ context.Context, _ foundation.Chat, _ int64, w io.Writer) error {
			_, err := io.WriteString(w, "Invented history")
			return err
		},
		Allocate: func(_ context.Context, target foundation.SwitchTarget) (foundation.ProviderSession, error) {
			return foundation.ProviderSession{ID: foundation.NewID(), ChatID: target.Chat.ID, Provider: target.Provider, NativeID: "invented-moved-native"}, nil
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
	result, err := store.ContinueWorkspace(t.Context(), foundation.WorkspaceContinuationRequest{ChatID: lead.ID, Workspace: destinationWorkspace, ExpectedGeneration: chat.Generation, ExpectedThrough: 0}, host)
	if err != nil {
		t.Fatal(err)
	}
	destination := result.Attachment.Chat.ID
	if a.knownBusID(destination) != lead.ID || a.knownBusID(lead.ID) != "" || a.chatOfBus(lead.ID) != destination || a.chatOfBus(destination) != "" {
		t.Fatal("committed recipient mapping disagrees")
	}
	if a.busIdentityOf(a.session(destination)) != lead.ID || a.currentStageOf(lead.ID) != destination {
		t.Fatal("runtime mapping disagrees")
	}
	if err = a.moveBusSession(lead.ID, destination, lead.ID); err != nil {
		t.Fatal(err)
	}
	if err = a.moveBusSession(lead.ID, destination, "wrong-recipient"); err == nil {
		t.Fatal("unrelated recipient accepted")
	}
	team, err := a.Team(destination)
	if err != nil || team.Group != group || team.Lead.Chat != destination || team.Lead.Bus != lead.ID || len(team.Members) != 1 || team.Members[0].Chat != member.ID {
		t.Fatal(team, err)
	}
	parent, err := a.ChatLead(member.ID)
	if err != nil || parent == nil || parent.Chat != destination || parent.Bus != lead.ID {
		t.Fatal(parent, err)
	}
	route, err := a.waitingRoute(lead.ID, workspace)
	if err != nil || route.Target != destination || route.Recipient != lead.ID || route.TargetRecipient != lead.ID || route.Cwd != destinationWorkspace {
		t.Fatal(route, err)
	}
	err = a.busHost().With(func(b *bus.Bus) error {
		saved, e := b.Session(t.Context(), lead.ID)
		if e == nil && saved.WorkspacePath != workspace {
			t.Fatal("recipient home workspace was changed")
		}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	graph, err := a.OrgChart()
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range graph.Chats {
		if node.Head == lead.ID {
			t.Fatal("superseded source counted as chart head")
		}
	}
	if err = store.DeleteChat(t.Context(), lead.ID, 1); err != nil {
		t.Fatal(err)
	}
	if a.chatOfBus(lead.ID) != destination || a.knownBusID(destination) != lead.ID {
		t.Fatal("hidden root broke recipient routing")
	}
	route, err = a.waitingRoute(destination, workspace)
	if err != nil || route.Target != destination || route.Cwd != destinationWorkspace {
		t.Fatal(route, err)
	}
	if err = store.DeleteChat(t.Context(), destination, 1); err != nil {
		t.Fatal(err)
	}
	if a.chatOfBus(lead.ID) != "" || a.knownBusID(destination) != "" {
		t.Fatal("deleted root revived after leaf deletion")
	}
}
