package foundation

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) needsRetainedDelete(ctx context.Context, id string) (bool, error) {
	var needed bool
	err := s.db.QueryRowContext(ctx, `SELECT recipient<>'' OR EXISTS(SELECT 1 FROM chat_history_owners WHERE owner_chat=c.id OR segment_chat=c.id) FROM chats c WHERE c.id=?`, id).Scan(&needed)
	return needed, err
}

func (s *Store) retireHistoryChat(ctx context.Context, id string, generation int64, retry *bool, drain func(context.Context) error) error {
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	if err := chatNotRecycled(ctx, s.db, id); err != nil {
		return err
	}
	chat, err := s.Chat(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if chat.Generation != generation {
		return ErrSwitchChanged
	}
	if retry != nil && *retry {
		return ErrInvalid
	}
	segments, err := s.HistorySegments(ctx, id, 0)
	if err != nil {
		return err
	}
	if drain != nil {
		if err = drain(ctx); err != nil {
			return err
		}
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var head bool
	if err = tx.QueryRowContext(ctx, "SELECT head FROM chats WHERE id=? AND generation=? AND visible=1 AND deleting=0", id, generation).Scan(&head); err != nil {
		return err
	}
	if err = retireHistoryOwnership(ctx, tx, id, segments, head); err != nil {
		return err
	}
	return tx.Commit()
}

func retireHistoryOwnership(ctx context.Context, tx *sql.Tx, id string, segments []HistorySegment, head bool) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM chat_restore_notifications WHERE chat_id=?", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE chats SET visible=0,head=0 WHERE id=?", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM chat_history_owners WHERE owner_chat=?", id); err != nil {
		return err
	}
	if head {
		for i := len(segments) - 2; i >= 0; i-- {
			var visible bool
			if err := tx.QueryRowContext(ctx, "SELECT visible=1 AND deleting=0 FROM chats WHERE id=?", segments[i].ChatID).Scan(&visible); err != nil {
				return err
			}
			if visible {
				if _, err := tx.ExecContext(ctx, "UPDATE chats SET head=1 WHERE id=?", segments[i].ChatID); err != nil {
					return err
				}
				break
			}
		}
	}
	// The candidate set contains at most 99 ancestors and the retired self.
	for _, segment := range segments {
		result, e := tx.ExecContext(ctx, `UPDATE chats SET deleting=1,reclaim_pending=1,head=0 WHERE id=? AND visible=0 AND NOT EXISTS(SELECT 1 FROM chat_history_owners WHERE segment_chat=?) AND NOT EXISTS(SELECT 1 FROM chat_recycle WHERE chat_id=chats.id)`, segment.ChatID, segment.ChatID)
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if n != 0 {
			// No visible owner needs these edges. Clear the surviving source's
			// outgoing edge too, allowing it to continue again after leaf deletion.
			if _, err := tx.ExecContext(ctx, "DELETE FROM workspace_continuations WHERE source=? OR destination=?", segment.ChatID, segment.ChatID); err != nil {
				return err
			}
		}
	}
	return nil
}

// PendingHistoryReclamation reads only the indexed durable reclamation queue.
func (s *Store) PendingHistoryReclamation(ctx context.Context, after string, limit int) ([]DeletionIdentity, error) {
	if limit < 1 || limit > 32 || !small(after) {
		return nil, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,generation FROM chats WHERE reclaim_pending=1 AND id>? ORDER BY id LIMIT ?", after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []DeletionIdentity{}
	for rows.Next() {
		var id DeletionIdentity
		if err = rows.Scan(&id.ChatID, &id.Generation); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

// ReclaimHistoryBatch performs at most one bounded SQL erasure batch. The final
// step uses the existing streaming artifact cleanup. The caller owns scheduling.
func (s *Store) ReclaimHistoryBatch(ctx context.Context, id DeletionIdentity) (bool, error) {
	release := deleteLocks.Lock(s.root + "\x00" + id.ChatID)
	defer release()
	var eligible bool
	err := s.db.QueryRowContext(ctx, `SELECT visible=0 AND deleting=1 AND reclaim_pending=1 AND generation=? AND NOT EXISTS(SELECT 1 FROM chat_history_owners WHERE segment_chat=c.id) AND NOT EXISTS(SELECT 1 FROM chat_recycle WHERE chat_id=c.id) FROM chats c WHERE id=?`, id.Generation, id.ChatID).Scan(&eligible)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !eligible {
		return false, ErrInvalid
	}
	for phase := range deleteStatements {
		n, e := s.deleteChatBatch(ctx, id.ChatID, id.Generation, phase)
		if e != nil {
			return false, e
		}
		if n != 0 {
			return false, nil
		}
	}
	return true, s.finishChatErasure(ctx, id.ChatID, id.Generation)
}
