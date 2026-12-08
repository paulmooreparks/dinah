package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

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
	if listing, e := a.cleanupRowFor(chat.ID); e != nil || len(listing.Removed) != 1 || !listing.Removed[0].Restorable {
		t.Fatal(listing, e)
	}
	if result := a.RestoreRemovedChat(chat.ID); result.OK || result.Error != inventedFailure.Error() || result.Row == nil || !result.Row.Restorable {
		t.Fatal(result)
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
	if result := a.RestoreRemovedChat(chat.ID); !result.OK || result.Row == nil || result.Row.Restorable {
		t.Fatal(result)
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
		if n, e := b.StoredSessionDeliveries(t.Context(), chat.ID); e != nil || n != 1 {
			t.Fatal("restore changed or duplicated retained delivery", n, e)
		}
		if available, e := b.RecipientAvailable(t.Context(), chat.ID); e != nil || !available {
			t.Fatal("restored recipient unavailable", available, e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if result := a.RestoreRemovedChat(chat.ID); result.OK {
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

func TestFoundationPublicRestoreAndRecoveryGuards(t *testing.T) {
	for _, scenario := range []string{"retained", "restoring", "restored_cleanup", "notification", "expired", "missing-workspace", "retaining"} {
		t.Run(scenario, func(t *testing.T) {
			a, store, _ := openFoundationDeleteTestApp(t)
			now := time.Now().UTC()
			a.chatCleanupHooks.Now = func() time.Time { return now }
			ws := t.TempDir()
			if scenario == "missing-workspace" {
				ws = filepath.Join(ws, "absent")
			}
			chat, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: ws, Title: "Invented recovery"})
			if err != nil {
				t.Fatal(err)
			}
			removed := now
			if scenario == "expired" {
				removed = now.Add(-31 * 24 * time.Hour)
			}
			entry, err := store.BeginRecycle(t.Context(), chat.ID, chat.Generation, removed)
			if err != nil {
				t.Fatal(err)
			}
			if scenario != "retaining" {
				if err = store.AdvanceRecycle(t.Context(), chat.ID, entry.Token, "retaining", "retained", removed); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "restoring" || scenario == "restored_cleanup" || scenario == "notification" {
				if err = store.AdvanceRecycle(t.Context(), chat.ID, entry.Token, "retained", "restoring", removed); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "restored_cleanup" || scenario == "notification" {
				if err = store.AdvanceRecycle(t.Context(), chat.ID, entry.Token, "restoring", "restored_cleanup", removed); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "notification" {
				if err = store.PublishRecycleRestore(t.Context(), chat.ID, entry.Token, removed); err != nil {
					t.Fatal(err)
				}
			}
			expected := scenario == "retained" || scenario == "restoring" || scenario == "restored_cleanup" || scenario == "notification"
			listing, err := a.cleanupRowFor(chat.ID)
			if err != nil || len(listing.Removed) != 1 || listing.Removed[0].Restorable != expected {
				t.Fatal(listing, err)
			}
			if scenario == "restoring" || scenario == "restored_cleanup" || scenario == "notification" {
				if err = a.reconcileChatRemovals(); err != nil {
					t.Fatal(err)
				}
			} else {
				// A sweep cannot authorize a new restore, even for a valid retained entry.
				if err = a.reconcileChatRemovals(); err != nil {
					t.Fatal(err)
				}
				if _, err = store.RecycleEntry(t.Context(), chat.ID); err != nil {
					t.Fatal("sweep changed unrequested restore", err)
				}
				if result := a.RestoreRemovedChat(chat.ID); result.OK != expected {
					t.Fatal(result)
				}
			}
			if a.session(chat.ID) != nil {
				t.Fatal("restore contacted provider")
			}
			if _, err = store.Chat(t.Context(), chat.ID); (err == nil) != expected {
				t.Fatal("incorrect visibility", err)
			}
		})
	}
}
