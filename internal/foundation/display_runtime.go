package foundation

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

type displayRuntime struct {
	enabled atomic.Bool
	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	wake    chan struct{}
}

func (r *displayRuntime) stop() {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}
func (s *Store) wakeDisplay() {
	s.display.mu.Lock()
	wake := s.display.wake
	s.display.mu.Unlock()
	if wake != nil {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

// StartDisplayProjection owns rebuild for this store lifetime. Schema creation
// belongs to the format transaction, never to a page read or worker startup.
func (s *Store) StartDisplayProjection(parent context.Context, changed func(string)) (func(), error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	var known int
	if err := s.db.QueryRowContext(parent, `SELECT 1 FROM sqlite_master WHERE type='table' AND name='display_state'`).Scan(&known); err != nil {
		return nil, err
	}
	s.display.mu.Lock()
	defer s.display.mu.Unlock()
	if s.display.done != nil {
		return nil, errors.New("display reconstruction already has a lifetime owner")
	}
	ctx, cancel := context.WithCancel(parent)
	s.display.cancel = cancel
	s.display.done = make(chan struct{})
	s.display.wake = make(chan struct{}, 1)
	s.display.enabled.Store(true)
	done, wake := s.display.done, s.display.wake
	go func() {
		defer close(done)
		defer s.display.enabled.Store(false)
		seedAfter := ""
		seeding := true
		timer := time.NewTicker(time.Minute)
		defer timer.Stop()
		for ctx.Err() == nil {
			if seeding {
				var err error
				seedAfter, seeding, err = s.seedDisplayChats(ctx, seedAfter)
				if err != nil && ctx.Err() == nil {
					seeding = false
				}
			}
			var chat string
			err := s.db.QueryRowContext(ctx, `SELECT d.chat_id FROM display_state d WHERE d.pending=1 AND d.error='' ORDER BY d.priority DESC,d.chat_id LIMIT 1`).Scan(&chat)
			if err == nil {
				batch, e := s.BackfillDisplayBatch(ctx, chat)
				if e == nil && (batch.Rows > 0 || batch.Error != "") && changed != nil {
					changed(chat)
				}
				if e != nil && ctx.Err() == nil {
					s.recordDisplayFailure(ctx, chat)
					if changed != nil {
						changed(chat)
					}
				}
				continue
			}
			if seeding {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-timer.C:
				seedAfter = ""
				seeding = true
			}
		}
	}()
	return s.display.stop, nil
}

func (s *Store) seedDisplayChats(ctx context.Context, after string) (string, bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM chats WHERE deleting=0 AND id>? ORDER BY id LIMIT 64`, after)
	if err != nil {
		return after, false, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return after, false, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return after, false, err
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return after, false, err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if _, err = setDisplayDemand(ctx, tx, id); err != nil {
			return after, false, err
		}
		after = id
	}
	return after, len(ids) == 64, tx.Commit()
}

func (s *Store) recordDisplayFailure(ctx context.Context, chat string) {
	s.writer.Lock()
	defer s.writer.Unlock()
	_, _ = s.db.ExecContext(ctx, `UPDATE display_state SET error='Display reconstruction failed. Raw history and export remain available.',pending=0 WHERE chat_id=?`, chat)
}

type DisplayBackfill struct {
	Rows    int
	Through int64
	More    bool
	Error   string
	Paused  bool
}

// BackfillDisplayBatch performs at most eight source projections and 64 KiB
// of source metadata in one transaction. Each source preview/typed read is
// independently bounded. Retrying a committed batch is harmless.
func (s *Store) BackfillDisplayBatch(ctx context.Context, chat string) (out DisplayBackfill, err error) {
	if !s.display.enabled.Load() {
		return out, errors.New("display reconstruction has not been enabled")
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	demand, e := setDisplayDemand(ctx, tx, chat)
	if e != nil {
		return out, e
	}
	if !demand.Eligible {
		out.Paused = true
		if err = tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT through_seq FROM display_state WHERE chat_id=?),0)`, chat).Scan(&out.Through); err != nil {
			return out, err
		}
		return out, tx.Commit()
	}
	if err = tx.QueryRowContext(ctx, `SELECT through_seq,error FROM display_state WHERE chat_id=?`, chat).Scan(&out.Through, &out.Error); err != nil {
		return out, err
	}
	if out.Error != "" || out.Through >= demand.Through {
		return out, tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, `SELECT seq,length(metadata) FROM messages WHERE chat_id=? AND seq>? AND seq<=? ORDER BY seq LIMIT 8`, chat, out.Through, demand.Through)
	if err != nil {
		return out, err
	}
	keys := []int64{}
	bytes := 0
	for rows.Next() {
		var seq int64
		var size int
		if err = rows.Scan(&seq, &size); err != nil {
			rows.Close()
			return out, err
		}
		if size > MetadataBytes {
			rows.Close()
			out.Error = "Display reconstruction failed. Raw history and export remain available."
			if _, err = tx.ExecContext(ctx, `UPDATE display_state SET error=?,pending=0 WHERE chat_id=?`, out.Error, chat); err != nil {
				return out, err
			}
			return out, tx.Commit()
		}
		if bytes+size > 64<<10 {
			break
		}
		keys = append(keys, seq)
		bytes += size
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, seq := range keys {
		if err = s.projectDisplayRaw(ctx, tx, MessageKey{chat, seq}); err != nil {
			return out, err
		}
		out.Rows++
		if err = tx.QueryRowContext(ctx, `SELECT through_seq,error FROM display_state WHERE chat_id=?`, chat).Scan(&out.Through, &out.Error); err != nil {
			return out, err
		}
		if out.Error != "" {
			break
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE display_state SET pending=CASE WHEN error<>'' THEN 0 ELSE EXISTS(SELECT 1 FROM messages WHERE chat_id=? AND seq>through_seq AND seq<=?) END,priority=? WHERE chat_id=?`, chat, demand.Through, -time.Now().UnixMicro(), chat); err != nil {
		return out, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT pending FROM display_state WHERE chat_id=?`, chat).Scan(&out.More); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

// RetryDisplayRebuild retains the successful contiguous prefix and retries
// only this source's failed suffix. Its caller supplies authorized chat scope.
func (s *Store) RetryDisplayRebuild(ctx context.Context, chat string) error {
	s.writer.Lock()
	err := func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(ctx, `UPDATE display_state SET error='',priority=1 WHERE chat_id=? AND EXISTS(SELECT 1 FROM chats WHERE id=? AND deleting=0)`, chat, chat)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrInvalid
		}
		if _, err = setDisplayDemand(ctx, tx, chat); err != nil {
			return err
		}
		return tx.Commit()
	}()
	s.writer.Unlock()
	if err != nil {
		return err
	}
	s.wakeDisplay()
	return nil
}

func (s *Store) commitDisplayRaw(ctx context.Context, tx *sql.Tx, key MessageKey) error {
	if err := s.projectDisplayRaw(ctx, tx, key); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.wakeDisplay()
	return nil
}
