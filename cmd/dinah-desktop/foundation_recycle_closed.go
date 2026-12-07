package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"

	"studio/internal/bus"
	"studio/internal/foundation"
)

// These private mutation helpers require chatCleanupMu. Public removal remains
// guarded until live runtime disposal, startup recovery and receiving complete.
func (a *App) stageClosedFoundationRecycle(id string) error {
	ctx := context.Background()
	if live := a.session(id); live != nil && (live.Open() || live.Working() || live.Receiving() || live.QueueCount() != 0 || live.PendingCount() != 0) {
		return refuseChatCleanup("Live chat cleanup is not enabled in this development phase.")
	}
	if _, _, active := a.busCoordinator().CurrentDeliveryAttempt(id); active {
		return refuseChatCleanup("Wait for this chat's opening to finish.")
	}
	if _, active := a.transferRunning.Load(id); active {
		return refuseChatCleanup("Wait for this chat's transfer to finish.")
	}
	entry, err := a.foundation.RecycleEntry(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		chat, e := a.foundation.Chat(ctx, id)
		if e != nil {
			return e
		}
		entry, err = a.foundation.BeginRecycle(ctx, id, chat.Generation, a.cleanupNow())
	}
	if err != nil {
		return err
	}
	if entry.Phase == "retained" {
		return nil
	}
	if entry.Phase != "retaining" {
		return refuseChatCleanup("Another cleanup operation is in progress.")
	}
	root, owns, err := a.foundation.RecycleRecipient(ctx, id, entry.Token)
	if err != nil {
		return err
	}
	if owns {
		if err = a.busHost().With(func(b *bus.Bus) error { return b.BinRecipient(ctx, root) }); err != nil {
			if undo := a.foundation.CancelRecycleReservation(ctx, id, entry.Token); undo != nil {
				return errors.Join(err, undo)
			}
			a.sendChatStates()
			return refuseChatCleanup(err.Error())
		}
	}
	if !entry.PinsSaved {
		for {
			n, e := a.foundation.ClearUnfinishedRecyclePinsBatch(ctx, id, entry.Token)
			if e != nil {
				return e
			}
			if n == 0 {
				break
			}
		}
	}
	pins := []chatCleanupPin{}
	if err = a.updateSettings(func(saved *Settings) error {
		pins = cleanupChatPins(*saved, []string{id})
		if !entry.PinsSaved {
			for _, pin := range pins {
				value, e := json.Marshal(pin.Pin)
				if e != nil {
					return e
				}
				if e = a.foundation.SaveRecyclePin(ctx, id, entry.Token, foundation.RecyclePin{WorkspaceID: pin.WorkspaceID, Position: pin.Index, Value: value}); e != nil {
					return e
				}
			}
			if e := a.foundation.MarkRecyclePinsSaved(ctx, id, entry.Token); e != nil {
				return e
			}
		}
		cleanupRemovePins(saved, []string{id})
		return nil
	}); err != nil {
		return err
	}
	a.revokeAppletSession(id)
	a.permissions().CancelSession(id)
	chat, err := a.foundation.RecycleChat(ctx, id, entry.Token)
	if err != nil {
		return err
	}
	a.cancelChatAppletWork(chat.Workspace, id)
	if err = a.foundation.AdvanceRecycle(ctx, id, entry.Token, "retaining", "retained", a.cleanupNow()); err != nil {
		return err
	}
	a.emitChatPins(pins)
	a.sendTeamStates()
	a.sendChatStates()
	a.emit("chat:removed", map[string]string{"sessionId": id})
	return nil
}

type foundationDisplayRestorer interface {
	RefreshDisplayOwner(context.Context, string) error
}

func (a *App) foundationRestoreDisplayHook() (func(context.Context, string) error, error) {
	if a.chatCleanupHooks.RefreshDisplayOwner != nil {
		return a.chatCleanupHooks.RefreshDisplayOwner, nil
	}
	if display, ok := any(a.foundation).(foundationDisplayRestorer); ok {
		return display.RefreshDisplayOwner, nil
	}
	return nil, errors.New("the reviewed display restore hook must be composed before Restore is enabled")
}

// foundationRestoreEligibility checks the same retained-entry boundary used by
// the public command and the listing. The mutation still rechecks the token
// and generation at each durable transition.
func (a *App) foundationRestoreEligibility(ctx context.Context, chat foundation.Chat, entry foundation.RecycleEntry) error {
	if _, err := a.foundationRestoreDisplayHook(); err != nil {
		return err
	}
	if entry.ExpiresAt <= a.cleanupNow().UnixNano() {
		return foundation.ErrRecycleExpired
	}
	switch entry.Phase {
	case "retained", "restoring", "restored_cleanup":
	default:
		return refuseChatCleanup("This entry is not ready for Restore.")
	}
	if info, err := os.Stat(chat.Workspace); err != nil || !info.IsDir() {
		return refuseChatCleanup("Restore requires this chat's workspace folder to exist.")
	}
	_, _, err := a.foundation.RecycleRestoreRecipient(ctx, chat.ID, entry.Token)
	return err
}
func (a *App) restoreClosedFoundationRecycle(id string) error {
	ctx := context.Background()
	refresh, err := a.foundationRestoreDisplayHook()
	if err != nil {
		return err
	}
	entry, err := a.foundation.RecycleEntry(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err = a.foundation.Chat(ctx, id); err != nil {
			return err
		}
		// Recovery after publication repeats only the idempotent notification.
		err = a.finishFoundationRestoreNotification(ctx, id, refresh)
		if err == nil {
			a.sendTeamStates()
			a.sendChatStates()
			a.emit("chat:restored", map[string]string{"sessionId": id})
		}
		return err
	}
	if err != nil {
		return err
	}
	chat, err := a.foundation.RecycleChat(ctx, id, entry.Token)
	if err != nil {
		return err
	}
	if err = a.foundationRestoreEligibility(ctx, chat, entry); err != nil {
		return err
	}
	if entry.Phase == "retained" {
		if err = a.foundation.AdvanceRecycle(ctx, id, entry.Token, "retained", "restoring", a.cleanupNow()); err != nil {
			return err
		}
		entry.Phase = "restoring"
	}
	if entry.Phase == "restoring" {
		workspace, position := "", -1
		for {
			page, e := a.foundation.RecyclePins(ctx, id, entry.Token, workspace, position, 32)
			if e != nil {
				return e
			}
			pins := []chatCleanupPin{}
			for _, saved := range page {
				var pin WorkspacePin
				if e = json.Unmarshal(saved.Value, &pin); e != nil {
					return e
				}
				pins = append(pins, chatCleanupPin{WorkspaceID: saved.WorkspaceID, Index: saved.Position, Pin: pin})
				workspace, position = saved.WorkspaceID, saved.Position
			}
			if len(pins) != 0 {
				if e = a.updateSettings(func(saved *Settings) error { cleanupRestorePins(saved, pins); return nil }); e != nil {
					return e
				}
				a.emitChatPins(pins)
			}
			if len(page) < 32 {
				break
			}
		}
		root, owns, e := a.foundation.RecycleRestoreRecipient(ctx, id, entry.Token)
		if e != nil {
			return e
		}
		if owns {
			if e = a.busHost().With(func(b *bus.Bus) error { return b.RestoreRecipient(ctx, root) }); e != nil {
				return e
			}
		}
		if e = a.foundation.AdvanceRecycle(ctx, id, entry.Token, "restoring", "restored_cleanup", a.cleanupNow()); e != nil {
			return e
		}
		entry.Phase = "restored_cleanup"
	}
	if entry.Phase != "restored_cleanup" {
		return refuseChatCleanup("This entry is not ready for Restore.")
	}
	for {
		n, e := a.foundation.ClearRestoredPinsBatch(ctx, id, entry.Token)
		if e != nil {
			return e
		}
		if n == 0 {
			break
		}
	}
	if err = a.foundation.PublishRecycleRestore(ctx, id, entry.Token, a.cleanupNow()); err != nil {
		return err
	}
	if err = a.finishFoundationRestoreNotification(ctx, id, refresh); err != nil {
		return err
	}
	a.sendTeamStates()
	a.sendChatStates()
	a.emit("chat:restored", map[string]string{"sessionId": id})
	return nil
}

func (a *App) finishFoundationRestoreNotification(ctx context.Context, id string, refresh func(context.Context, string) error) error {
	generation, pending, err := a.foundation.RestoreNotification(ctx, id)
	if err != nil {
		return err
	}
	if !pending {
		return refuseChatCleanup("This chat is not awaiting Restore completion.")
	}
	if err = refresh(ctx, id); err != nil {
		return err
	}
	return a.foundation.AcknowledgeRestoreNotification(ctx, id, generation)
}

// Resume only durable, explicitly started restores. A failed attempt remains
// retryable through the same public command and the next bounded sweep.
func (a *App) reconcileFoundationRestores() error {
	ctx := context.Background()
	var result error
	after := ""
	for {
		ids, err := a.foundation.ListRestoreWork(ctx, after, 100)
		if err != nil {
			return errors.Join(result, err)
		}
		for _, id := range ids {
			result = errors.Join(result, a.restoreClosedFoundationRecycle(id))
			after = id
		}
		if len(ids) < 100 {
			return result
		}
	}
}
