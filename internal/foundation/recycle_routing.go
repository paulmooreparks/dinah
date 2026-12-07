package foundation

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) RestoreNotification(ctx context.Context, id string) (generation int64, pending bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT generation FROM chat_restore_notifications WHERE chat_id=?", id).Scan(&generation)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return generation, err == nil, err
}

func (s *Store) AcknowledgeRestoreNotification(ctx context.Context, id string, generation int64) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	result, err := s.db.ExecContext(ctx, "DELETE FROM chat_restore_notifications WHERE chat_id=? AND generation=?", id, generation)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrRecycleChanged
	}
	return nil
}

// RecycleRecipient is cleanup metadata, not a runtime routing capability.
func (s *Store) RecycleRecipient(ctx context.Context, id, token string) (root string, owns bool, err error) {
	if err = checkRecycleToken(ctx, s.db, id, token, ""); err != nil {
		return
	}
	err = s.db.QueryRowContext(ctx, "SELECT COALESCE(NULLIF(recipient,''),id),head FROM chats WHERE id=? AND deleting=0", id).Scan(&root, &owns)
	return
}

func (s *Store) RecycleRestoreRecipient(ctx context.Context, id, token string) (root string, owns bool, err error) {
	root, head, err := s.RecycleRecipient(ctx, id, token)
	if err != nil {
		return "", false, err
	}
	var other bool
	err = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM chats WHERE id<>? AND head=1 AND deleting=0 AND COALESCE(NULLIF(recipient,''),id)=?)", id, root).Scan(&other)
	if err != nil {
		return "", false, err
	}
	if head && other {
		return "", false, ErrRecycleChanged
	}
	return root, head || !other, nil
}

// CancelRecycleReservation compensates a host refusal before pin/bus effects.
// A reservation with any restore snapshot or later phase cannot be cancelled.
func (s *Store) CancelRecycleReservation(ctx context.Context, id, token string) error {
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = checkRecycleToken(ctx, tx, id, token, "retaining"); err != nil {
		return err
	}
	entry, err := recycleEntry(ctx, tx, id)
	if err != nil {
		return err
	}
	if entry.PinsSaved {
		return ErrRecycleChanged
	}
	var snapshots bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM recycle_pins WHERE chat_id=?) OR EXISTS(SELECT 1 FROM recycle_native_results WHERE chat_id=?)", id, id).Scan(&snapshots); err != nil {
		return err
	}
	if snapshots {
		return ErrRecycleChanged
	}
	if _, err = tx.ExecContext(ctx, "UPDATE chats SET visible=1 WHERE id=? AND deleting=0", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM chat_recycle WHERE chat_id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// ListRestoreWork returns only previously authorized, unfinished restorations.
// A retained entry must still receive an explicit Restore command.
func (s *Store) ListRestoreWork(ctx context.Context, after string, limit int) ([]string, error) {
	if !small(after) || limit < 1 || limit > 100 {
		return nil, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT chat_id FROM chat_recycle WHERE chat_id>? AND phase IN ('restoring','restored_cleanup') UNION SELECT chat_id FROM chat_restore_notifications WHERE chat_id>? ORDER BY chat_id LIMIT ?`, after, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
