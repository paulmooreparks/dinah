package foundation

import (
	"context"
	"database/sql"
)

// Schema 5 is still development-only. Existing isolated checkpoints need this
// additive metadata column without a message/body scan or startup worker.
func initializeRecycleHostSchema(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "PRAGMA table_info(chat_recycle)")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, required, primary int
		var name, kind string
		var fallback any
		if err = rows.Scan(&cid, &name, &kind, &required, &fallback, &primary); err != nil {
			rows.Close()
			return err
		}
		found = found || name == "pins_saved"
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if !found {
		_, err = tx.ExecContext(ctx, "ALTER TABLE chat_recycle ADD COLUMN pins_saved INTEGER NOT NULL DEFAULT 0 CHECK(pins_saved IN (0,1))")
	}
	return err
}

func (s *Store) MarkRecyclePinsSaved(ctx context.Context, id, token string) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	result, err := s.db.ExecContext(ctx, "UPDATE chat_recycle SET pins_saved=1 WHERE chat_id=? AND token=? AND phase='retaining'", id, token)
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

func (s *Store) ClearUnfinishedRecyclePinsBatch(ctx context.Context, id, token string) (int64, error) {
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	entry, err := recycleEntry(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	if entry.Token != token || token == "" || entry.Phase != "retaining" || entry.PinsSaved {
		return 0, ErrRecycleChanged
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM recycle_pins WHERE (chat_id,workspace_id,position) IN (SELECT chat_id,workspace_id,position FROM recycle_pins WHERE chat_id=? ORDER BY workspace_id,position LIMIT 32)", id)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
