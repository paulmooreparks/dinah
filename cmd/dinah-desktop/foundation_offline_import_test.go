package main

import (
	"context"
	"testing"
	"time"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/layout"
)

func TestFoundationOfflineImportPreservesBusRoutingAfterReopen(t *testing.T) {
	a, store, root := openFoundationDeleteTestApp(t)
	ctx := t.Context()
	home, move, recorded, unknownHome := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	recipient, unknownRecipient, leadID := "window-opaque-雪", "window-unknown-original", "window-invented-lead"
	var group string
	var original int64
	var pending int
	evidence := []foundation.OfflineRecipient{}
	if err := a.busHost().With(func(b *bus.Bus) error {
		member, err := b.RegisterSession(ctx, recipient, home, "Invented member")
		if err != nil {
			return err
		}
		unknown, err := b.RegisterSession(ctx, unknownRecipient, unknownHome, "Invented unknown workspace evidence")
		if err != nil {
			return err
		}
		lead, err := b.RegisterSession(ctx, leadID, home, "Invented lead")
		if err != nil {
			return err
		}
		for _, session := range []bus.Session{member, unknown} {
			joined, err := b.Session(ctx, session.ID)
			if err != nil {
				return err
			}
			evidence = append(evidence, foundation.OfflineRecipient{ID: joined.ID, WorkspacePath: joined.WorkspacePath})
		}
		room, err := b.CreateGroup(ctx, bus.Sender{}, "Invented team", []string{member.Address(), lead.Address()})
		if err != nil {
			return err
		}
		group = room.Name
		if _, _, err = b.MakeGroupTeam(ctx, group, leadID); err != nil {
			return err
		}
		m, err := b.Send(ctx, bus.Sender{}, member.Address(), "Original invented pending message", nil, 0)
		if err != nil {
			return err
		}
		original = m.ID
		pending, err = b.PendingSessionDeliveries(ctx, recipient)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	source := foundation.OfflineChat{Chat: foundation.Chat{ID: "legacy-provider-root", Workspace: home, Title: "Invented old stage", Generation: 1}, Recipient: recipient, TranscriptWorkspace: home}
	head := foundation.OfflineChat{Chat: foundation.Chat{ID: "legacy-provider-head", Workspace: move, Title: "Invented head", Generation: 1, Head: true}, Recipient: recipient, TranscriptWorkspace: move, Parent: &foundation.WorkspaceContinuationLink{Source: source.Chat.ID, Destination: "legacy-provider-head", Through: 0}}
	unknown := foundation.OfflineChat{Chat: foundation.Chat{ID: "legacy-unknown-workspace", Workspace: recorded, Title: "Invented recorded workspace", Generation: 1, Head: true}, Recipient: unknownRecipient}
	plan := foundation.OfflineImportPlan{ID: "invented-routing", CapturedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Recipients: evidence, Chats: []foundation.OfflineChat{head, unknown, source}}
	if _, err := store.ImportOffline(ctx, plan, func(context.Context) (func(), error) { return func() {}, nil }); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	a.foundation = reopened
	for _, test := range []struct{ id, recipient, workspace, home string }{{head.Chat.ID, recipient, move, home}, {unknown.Chat.ID, unknownRecipient, recorded, unknownHome}} {
		if a.chatOfBus(test.recipient) != test.id || a.knownBusID(test.id) != test.recipient || a.busSessionID(test.id) != test.recipient {
			t.Fatalf("route mismatch for %s", test.id)
		}
		c, err := reopened.Chat(ctx, test.id)
		if err != nil || c.Workspace != test.workspace {
			t.Fatal(c, err)
		}
		originalHome, err := reopened.RecipientWorkspace(ctx, test.recipient)
		if err != nil || originalHome != test.home {
			t.Fatal(originalHome, err)
		}
	}
	workspaceEvidence, imported, err := reopened.ImportedChatEvidence(ctx, unknown.Chat.ID)
	if err != nil || !imported || workspaceEvidence != "" {
		t.Fatal(workspaceEvidence, imported, err)
	}
	if a.knownBusID(source.Chat.ID) != "" {
		t.Fatal("earlier stage owns recipient")
	}
	if err := a.busHost().With(func(b *bus.Bus) error {
		member, err := b.RegisterSession(ctx, recipient, move, "Invented reopened member")
		if err != nil {
			return err
		}
		if !layout.SamePath(member.WorkspacePath, home) {
			t.Error("re-registration changed original bus home")
		}
		prior, err := b.Message(ctx, original)
		if err != nil {
			return err
		}
		if prior.Text != "Original invented pending message" {
			t.Error("original message changed")
		}
		count, err := b.PendingSessionDeliveries(ctx, recipient)
		if err != nil {
			return err
		}
		if count != pending {
			t.Error("original queue changed")
		}
		if _, err = b.Send(ctx, bus.Sender{}, member.Address(), "New invented message", nil, 0); err != nil {
			return err
		}
		count, err = b.PendingSessionDeliveries(ctx, recipient)
		if err != nil {
			return err
		}
		if count != pending+1 {
			t.Error("new delivery did not reach original recipient")
		}
		members, err := b.RoomMembers(ctx, group)
		if err != nil {
			return err
		}
		found := false
		for _, m := range members {
			if m.Key == recipient {
				found = true
			}
		}
		if !found {
			t.Error("group membership moved")
		}
		team, err := b.TeamMembers(ctx, leadID)
		if err != nil {
			return err
		}
		found = false
		for _, m := range team {
			if m.Session == recipient {
				found = true
			}
		}
		if !found {
			t.Error("team membership moved")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if a.knownBusID(head.Chat.ID) != recipient {
		t.Fatal("reopen lost route")
	}
}
