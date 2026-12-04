package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"studio/internal/bus"
	"studio/internal/foundation"
)

func TestClosedFoundationRecyclePinsQueueAndResumableDisplayNotification(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	if err := foundation.InitFresh(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.foundation = store
	workspace := t.TempDir()
	state, err := a.SetWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	chat, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: workspace, Title: "Invented closed chat"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(t.Context(), foundation.ProviderSession{ID: "invented-copy", ChatID: chat.ID, Provider: "codex", NativeID: "invented-native"}); err != nil {
		t.Fatal(err)
	}
	workspaceID := state.WorkspaceRecords[0].ID
	for _, pin := range []WorkspacePin{{Kind: "chat", Session: "unrelated-first", Title: "First"}, {Kind: "chat", Session: chat.ID, Title: "Selected"}, {Kind: "chat", Session: "unrelated-last", Title: "Last"}} {
		if _, err = a.PinWorkspaceItem(workspaceID, pin); err != nil {
			t.Fatal(err)
		}
	}
	var target bus.Session
	if err = a.busHost().With(func(b *bus.Bus) error {
		var e error
		target, e = b.RegisterSession(t.Context(), chat.ID, workspace, "Invented closed chat")
		if e != nil {
			return e
		}
		_, e = b.Send(t.Context(), bus.Sender{}, target.Address(), "Invented retained message", nil, 0)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	mutate := func(action func(string) error) error {
		a.chatCleanupMu.Lock()
		defer a.chatCleanupMu.Unlock()
		return action(chat.ID)
	}
	beforeCalls := len(conn.calls.Snapshot())
	if err = mutate(a.stageClosedFoundationRecycle); err != nil {
		t.Fatal(err)
	}
	entry, err := store.RecycleEntry(t.Context(), chat.ID)
	if err != nil || entry.Phase != "retained" || !entry.PinsSaved {
		t.Fatal(entry, err)
	}
	if _, err = a.PinWorkspaceItem(workspaceID, WorkspacePin{Kind: "chat", Session: chat.ID, Title: "Stale selected pin"}); err == nil {
		t.Fatal("stale pin recreated a recycled chat pin")
	}
	if err = a.busHost().With(func(b *bus.Bus) error {
		if count, e := b.StoredSessionDeliveries(t.Context(), chat.ID); e != nil || count != 1 {
			t.Fatal(count, e)
		}
		if _, e := b.Send(t.Context(), bus.Sender{}, target.Address(), "Must refuse", nil, 0); e == nil {
			t.Fatal("binned recipient accepted new delivery")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	refreshes := 0
	restoredEvents := 0
	a.sink = func(name string, _ any) {
		if name == "chat:restored" {
			restoredEvents++
		}
	}
	inventedFailure := errors.New("invented notification interruption")
	a.chatCleanupHooks.RefreshDisplayOwner = func(ctx context.Context, id string) error {
		refreshes++
		if _, e := store.Chat(ctx, id); e != nil {
			t.Fatal("display hook ran before visibility committed", e)
		}
		if refreshes == 1 {
			return inventedFailure
		}
		return nil
	}
	if err = mutate(a.restoreClosedFoundationRecycle); !errors.Is(err, inventedFailure) {
		t.Fatal(err)
	}
	if restoredEvents != 0 {
		t.Fatal("restore event preceded pending notification completion")
	}
	if _, pending, e := store.RestoreNotification(t.Context(), chat.ID); e != nil || !pending {
		t.Fatal("interrupted notification was not durable", pending, e)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = foundation.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.foundation = store
	if err = mutate(a.restoreClosedFoundationRecycle); err != nil {
		t.Fatal(err)
	}
	if refreshes != 2 || restoredEvents != 1 || len(conn.calls.Snapshot()) != beforeCalls || a.session(chat.ID) != nil {
		t.Fatal("closed lifecycle contacted provider or failed notification replay", refreshes, conn.calls.Snapshot())
	}
	pins := a.State().WorkspaceRecords[0].Pins
	if len(pins) != 3 || pins[0].Session != "unrelated-first" || pins[1].Session != chat.ID || pins[2].Session != "unrelated-last" {
		t.Fatal("pin positions were not restored", pins)
	}
	if err = a.busHost().With(func(b *bus.Bus) error {
		n, _, e := b.Doorbell(t.Context(), chat.ID)
		if e != nil || n != 0 {
			t.Fatal("restore woke retained queue", n, e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = mutate(a.restoreClosedFoundationRecycle); err == nil {
		t.Fatal("ordinary active chat accepted as a new Restore")
	}
}

func TestClosedFoundationRecycleTeamLeadRefusalRestoresEmptyReservation(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	workspace := t.TempDir()
	chat, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: workspace, Title: "Invented protected lead"})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.busHost().With(func(b *bus.Bus) error {
		lead, e := b.RegisterSession(t.Context(), chat.ID, workspace, "Invented protected lead")
		if e != nil {
			return e
		}
		member, e := b.RegisterSession(t.Context(), "window-invented-protected-member", workspace, "Invented member")
		if e != nil {
			return e
		}
		_, e = b.SetLead(t.Context(), member.ID, lead.ID)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	a.chatCleanupMu.Lock()
	err = a.stageClosedFoundationRecycle(chat.ID)
	a.chatCleanupMu.Unlock()
	if err == nil {
		t.Fatal("current team lead was staged")
	}
	current, err := store.Chat(t.Context(), chat.ID)
	if err != nil || current.Generation != chat.Generation {
		t.Fatal("refusal did not restore unchanged chat admission", current, err)
	}
	if _, err = store.RecycleEntry(t.Context(), chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("refusal left a partial reservation", err)
	}
	if err = a.busHost().With(func(b *bus.Bus) error {
		available, e := b.RecipientAvailable(t.Context(), chat.ID)
		if e != nil || !available {
			t.Fatal("refusal changed bus eligibility", available, e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
