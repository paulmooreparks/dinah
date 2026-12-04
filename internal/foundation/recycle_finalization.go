package foundation

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrChatFinalized = errors.New("this chat was permanently deleted")

func (s *Store) ChatTombstoned(ctx context.Context, id string) (bool, error) {
	var removed bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?)", id).Scan(&removed)
	return removed, err
}

// ChatDraftErased protects UI-state replacement from stale pages. Staging alone
// retains the draft; finalization and the permanent ID tombstone exclude it.
func (s *Store) ChatDraftErased(ctx context.Context, id string) (bool, error) {
	var erased bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?) OR EXISTS(SELECT 1 FROM chat_recycle WHERE chat_id=? AND phase IN ('finalizing','erasing'))", id, id).Scan(&erased)
	return erased, err
}

// FinalizeRecycleBatch is called only after host finalization effects complete.
// It verifies recorded native outcomes before erasing restore metadata in batches.
// done means ownership release committed; physical erasure remains queued.
func (s *Store) FinalizeRecycleBatch(ctx context.Context, id, token string) (done bool, err error) {
	if token == "" {
		return false, ErrInvalid
	}
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	entry, err := recycleEntry(ctx, tx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			var finalized bool
			if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?)", id).Scan(&finalized); e != nil {
				return false, e
			}
			if finalized {
				return true, nil
			}
		}
		return false, err
	}
	if entry.Token != token || entry.Phase != "finalizing" && entry.Phase != "erasing" {
		return false, ErrRecycleChanged
	}
	if entry.Phase == "finalizing" {
		var unfinished bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM provider_sessions p WHERE p.chat_id=? AND NOT EXISTS(SELECT 1 FROM recycle_native_results r WHERE r.chat_id=p.chat_id AND r.session_id=p.id))`, id).Scan(&unfinished); err != nil {
			return false, err
		}
		if unfinished {
			return false, ErrRecycleChanged
		}
		if _, err = tx.ExecContext(ctx, "UPDATE chat_recycle SET phase='erasing' WHERE chat_id=?", id); err != nil {
			return false, err
		}
	}
	for _, statement := range []string{
		"DELETE FROM recycle_pins WHERE (chat_id,workspace_id,position) IN (SELECT chat_id,workspace_id,position FROM recycle_pins WHERE chat_id=? ORDER BY workspace_id,position LIMIT 32)",
		"DELETE FROM recycle_native_results WHERE (chat_id,session_id) IN (SELECT chat_id,session_id FROM recycle_native_results WHERE chat_id=? ORDER BY session_id LIMIT 32)",
	} {
		result, e := tx.ExecContext(ctx, statement, id)
		if e != nil {
			return false, e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return false, e
		}
		if n != 0 {
			return false, tx.Commit()
		}
	}
	segments, err := historySegments(ctx, tx, id, 0)
	if err != nil {
		return false, err
	}
	var head bool
	if err = tx.QueryRowContext(ctx, "SELECT head FROM chats WHERE id=? AND visible=0 AND deleting=0 AND generation=?", id, entry.Generation).Scan(&head); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM chat_recycle WHERE chat_id=?", id); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO chat_tombstones(chat_id) VALUES(?) ON CONFLICT DO NOTHING", id); err != nil {
		return false, err
	}
	if err = retireHistoryOwnership(ctx, tx, id, segments, head); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

type RecycleFinalizationReason string

const (
	RecycleDeleteNow RecycleFinalizationReason = "explicit"
	RecycleExpiry    RecycleFinalizationReason = "expiry"
)

// BeginRecycleFinalization reserves a retained entry before any native attempt.
// The application owns person authorization for Delete Now and Empty Bin.
func (s *Store) BeginRecycleFinalization(ctx context.Context, id, token string, reason RecycleFinalizationReason, now time.Time) error {
	if !validRecycleTime(now) || reason != RecycleDeleteNow && reason != RecycleExpiry {
		return ErrInvalid
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	entry, err := recycleEntry(ctx, tx, id)
	if err != nil {
		return err
	}
	expiringInterruptedPhase := reason == RecycleExpiry && (entry.Phase == "retaining" || entry.Phase == "restoring" || entry.Phase == "restored_cleanup")
	if token == "" || entry.Token != token || entry.Phase != "retained" && entry.Phase != "finalizing" && !expiringInterruptedPhase {
		return ErrRecycleChanged
	}
	if entry.Phase == "finalizing" {
		return nil
	}
	if reason == RecycleExpiry && entry.ExpiresAt > now.UnixNano() {
		return ErrRecycleChanged
	}
	if _, err = tx.ExecContext(ctx, "UPDATE chat_recycle SET phase='finalizing' WHERE chat_id=? AND token=?", id, token); err != nil {
		return err
	}
	return tx.Commit()
}
