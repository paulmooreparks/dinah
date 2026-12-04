package foundation

import (
	"context"
	"database/sql"
)

func setDisplayDemand(ctx context.Context, tx *sql.Tx, source string) (HistoryProjectionDemand, error) {
	demand, err := historyProjectionDemand(ctx, tx, source)
	if err != nil {
		return demand, err
	}
	if !demand.Eligible {
		_, err = tx.ExecContext(ctx, `UPDATE display_state SET pending=0 WHERE chat_id=?`, source)
		return demand, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO display_state(chat_id,pending) VALUES(?,?) ON CONFLICT(chat_id) DO UPDATE SET pending=CASE WHEN error='' AND through_seq<? THEN 1 ELSE 0 END`, source, demand.Through > 0, demand.Through)
	return demand, err
}

// RefreshDisplayOwner rechecks at most 100 source demands after an ownership
// visibility commit. Call it after releasing the metadata writer transaction.
// It neither starts a worker nor grants authority to read source history.
func (s *Store) RefreshDisplayOwner(ctx context.Context, owner string) error {
	if !s.display.enabled.Load() {
		return nil
	}
	segments, err := s.HistorySegments(ctx, owner, 0)
	if err != nil {
		return err
	}
	err = func() error {
		s.writer.Lock()
		defer s.writer.Unlock()
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, segment := range segments {
			if _, err = setDisplayDemand(ctx, tx, segment.ChatID); err != nil {
				return err
			}
		}
		return tx.Commit()
	}()
	if err == nil {
		s.wakeDisplay()
	}
	return err
}
