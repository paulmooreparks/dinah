package main

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"studio/internal/foundation"
)

// foundationDeletionAllowed checks durable deletion availability. Switching
// gates new ordinary runs through Store.WithChatAdmission and Conversation
// admission; already-owned runners and controlled handoffs still must finish.
func (a *App) foundationDeletionAllowed(id string) error {
	if a == nil || a.foundation == nil || id == "" {
		return nil
	}
	if _, err := a.foundation.Chat(context.Background(), id); err != nil {
		return err
	}
	return nil
}

func (a *App) foundationDrainTimeout() time.Duration {
	return 5 * time.Second
}

// foundationStopAndDrain marks live switching to block new admission, cancels
// permission waits, drains provider runners through final CommitTurn via
// WaitProviderRuns, joins already-admitted incoming handlers via
// WriteNativeAttachment, and detaches the live runtime. On drain failure it
// clears only switching state owned by this call and leaves the runtime intact.
func (a *App) foundationStopAndDrain(ctx context.Context, id string) error {
	s := a.session(id)
	if s == nil {
		a.permissions().CancelSession(id)
		a.revokeAppletSession(id)
		if a.queueStore != nil {
			a.queueStore.Forget(id)
		}
		return nil
	}
	ownedSwitching := false
	if !s.Switching() {
		s.SetSwitching(true)
		ownedSwitching = true
	}
	a.permissions().CancelSession(id)
	a.revokeAppletSession(id)
	if s.Working() {
		_ = a.turnIO().CancelConversation(s)
	}
	drainCtx, cancel := context.WithTimeout(ctx, a.foundationDrainTimeout())
	defer cancel()
	if err := s.WaitProviderRuns(drainCtx); err != nil {
		if ownedSwitching {
			s.SetSwitching(false)
		}
		return errors.Join(errors.New("active provider runner did not drain before deletion"), err)
	}
	// Acquire the attachment write lease outside App.mu to join all
	// already-admitted incoming handlers before detaching from runtime.
	releaseAttachment := s.WriteNativeAttachment()
	a.mu.Lock()
	a.runtime.RemoveConversationLocked(id)
	a.mu.Unlock()
	s.Close()
	releaseAttachment()

	a.subagentService().Disconnect(s)
	a.busCoordinator().LeaveBus(s)
	a.chatLogs().Close(id)
	if a.queueStore != nil {
		a.queueStore.Forget(id)
	}
	return nil
}

func (a *App) foundationFindDeletingGeneration(ctx context.Context, id string) (int64, bool, error) {
	after := ""
	for {
		page, err := a.foundation.ListDeletingChats(ctx, after, 100)
		if err != nil {
			return 0, false, err
		}
		for _, item := range page {
			if item.ChatID == id {
				return item.Generation, true, nil
			}
		}
		if len(page) < 100 {
			return 0, false, nil
		}
		after = page[len(page)-1].ChatID
	}
}

func (a *App) foundationRemoveChat(id string) error {
	if a.foundation == nil {
		return foundation.ErrProfileFormat
	}
	if id == "" {
		return refuseChatCleanup("A chat ID is required to delete a chat.")
	}

	ctx := context.Background()
	var expectedGeneration int64
	retry := false
	chat, err := a.foundation.Chat(ctx, id)
	switch {
	case err == nil:
		expectedGeneration = chat.Generation
	case errors.Is(err, sql.ErrNoRows):
		if drainErr := a.foundationStopAndDrain(ctx, id); drainErr != nil {
			return drainErr
		}
		return nil
	case errors.Is(err, foundation.ErrChatDeleting):
		gen, found, findErr := a.foundationFindDeletingGeneration(ctx, id)
		if findErr != nil {
			return findErr
		}
		if !found {
			return nil
		}
		expectedGeneration = gen
		retry = true
	default:
		return err
	}

	return a.foundationExecuteDelete(ctx, id, expectedGeneration, retry)
}

func (a *App) foundationExecuteDelete(ctx context.Context, id string, expectedGeneration int64, retry bool) error {
	err := a.foundation.DeleteChatWithLifecycle(ctx, id, expectedGeneration, retry, func(drainCtx context.Context) error {
		return a.foundationStopAndDrain(drainCtx, id)
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	a.sendTeamStates()
	a.sendChatStates()
	return nil
}

// ListDeletingChats returns paged stable identities for chats whose deletion
// was interrupted and requires an explicit retry after restart or failure.
func (a *App) ListDeletingChats(after string, limit int) ([]foundation.DeletionIdentity, error) {
	if a.foundation == nil {
		return nil, foundation.ErrProfileFormat
	}
	if limit <= 0 {
		limit = 100
	}
	return a.foundation.ListDeletingChats(context.Background(), after, limit)
}

// RetryDeletingChat explicitly retries deletion for an interrupted chat using
// its decimal-string generation from ListDeletingChats. Generation and durable
// deleting state are validated under the shared store serializer before any
// runtime drain or detachment, so a stale retry leaves any active runtime
// untouched.
func (a *App) RetryDeletingChat(id, expectedGeneration string) error {
	if a.foundation == nil {
		return foundation.ErrProfileFormat
	}
	if id == "" {
		return foundation.ErrInvalid
	}
	gen, err := strconv.ParseInt(expectedGeneration, 10, 64)
	if err != nil || gen < 1 {
		return foundation.ErrInvalid
	}
	return a.foundationExecuteDelete(context.Background(), id, gen, true)
}
