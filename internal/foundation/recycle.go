package foundation

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const recycleSchema = `
CREATE TABLE IF NOT EXISTS chat_recycle(chat_id TEXT PRIMARY KEY REFERENCES chats(id),token TEXT NOT NULL UNIQUE,generation INTEGER NOT NULL,removed_at INTEGER NOT NULL,expires_at INTEGER NOT NULL,pins_saved INTEGER NOT NULL DEFAULT 0 CHECK(pins_saved IN (0,1)),phase TEXT NOT NULL CHECK(phase IN ('retaining','retained','restoring','restored_cleanup','finalizing','erasing')));
CREATE INDEX IF NOT EXISTS recycle_expiry ON chat_recycle(expires_at,chat_id);
CREATE TABLE IF NOT EXISTS chat_tombstones(chat_id TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS chat_restore_notifications(chat_id TEXT PRIMARY KEY,generation INTEGER NOT NULL);
`

var ErrChatRecycled = errors.New("the chat is reserved by the Recycle Bin")
var ErrRecycleChanged = errors.New("the Recycle Bin operation changed; refresh before retrying")
var ErrRecycleExpired = errors.New("the thirty-day restore period has expired")

func validRecycleTime(now time.Time) bool {
	return !now.IsZero() && time.Unix(0, now.UnixNano()).Equal(now) && time.Unix(0, now.Add(30*24*time.Hour).UnixNano()).Equal(now.Add(30*24*time.Hour))
}

func chatNotRecycled(ctx context.Context, q chatQueryer, id string) error {
	var recycled bool
	if err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM chat_recycle WHERE chat_id=?)", id).Scan(&recycled); err != nil {
		return err
	}
	if recycled {
		return ErrChatRecycled
	}
	return nil
}

type RecycleEntry struct {
	ChatID     string `json:"chatId"`
	Token      string `json:"token"`
	Generation int64  `json:"generation,string"`
	RemovedAt  int64  `json:"removedAt,string"`
	ExpiresAt  int64  `json:"expiresAt,string"`
	Phase      string `json:"phase"`
	PinsSaved  bool   `json:"pinsSaved"`
}

func recycleEntry(ctx context.Context, q chatQueryer, id string) (RecycleEntry, error) {
	var entry RecycleEntry
	err := q.QueryRowContext(ctx, "SELECT chat_id,token,generation,removed_at,expires_at,phase,pins_saved FROM chat_recycle WHERE chat_id=?", id).Scan(&entry.ChatID, &entry.Token, &entry.Generation, &entry.RemovedAt, &entry.ExpiresAt, &entry.Phase, &entry.PinsSaved)
	return entry, err
}

func (s *Store) RecycleEntry(ctx context.Context, id string) (RecycleEntry, error) {
	return recycleEntry(ctx, s.db, id)
}

// BeginRecycle reserves metadata only. The host must check runtime/team policy
// and finish disposal before advancing retaining to retained. No history,
// provider attachment or inherited ownership is released by this operation.
func (s *Store) BeginRecycle(ctx context.Context, id string, generation int64, now time.Time) (RecycleEntry, error) {
	if id == "" || !small(id) || generation < 1 || !validRecycleTime(now) {
		return RecycleEntry{}, ErrInvalid
	}
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	return s.beginRecycleLocked(ctx, id, generation, now)
}

// RecycleChatWithLifecycle reserves a chat for the Recycle Bin after the host has
// shown, under the per-chat serializer that switching, admission and deletion share,
// that the chat is not busy and has stopped and drained it. busy returns the host's
// refusal when a run, a switch, an opening or queued work is in progress; its error
// is returned as it is and the chat is left as it was, visible and unchanged. drain
// runs only when busy returned nil. Both run under the serializer without a SQL
// transaction and must not reenter serialized store operations, and completion of
// registered provider runs must not acquire the serializer held here (the rule of
// DeleteChatWithLifecycle). The reservation is written under the same hold, so no
// run or switch can be admitted between the check, the drain and the reservation.
func (s *Store) RecycleChatWithLifecycle(ctx context.Context, id string, generation int64, now time.Time, busy func() error, drain func(context.Context) error) (RecycleEntry, error) {
	if id == "" || !small(id) || generation < 1 || !validRecycleTime(now) || busy == nil || drain == nil {
		return RecycleEntry{}, ErrInvalid
	}
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	if err := ctx.Err(); err != nil {
		return RecycleEntry{}, err
	}
	if _, err := recycleEntry(ctx, s.db, id); err == nil {
		// A reservation already exists: it is resumed as BeginRecycle resumes it.
		return s.beginRecycleLocked(ctx, id, generation, now)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return RecycleEntry{}, err
	}
	if err := chatAvailable(ctx, s.db, id); err != nil {
		return RecycleEntry{}, err
	}
	var current int64
	if err := s.db.QueryRowContext(ctx, "SELECT generation FROM chats WHERE id=?", id).Scan(&current); err != nil {
		return RecycleEntry{}, err
	}
	if current != generation {
		return RecycleEntry{}, ErrSwitchChanged
	}
	if err := busy(); err != nil {
		return RecycleEntry{}, err
	}
	if err := drain(ctx); err != nil {
		return RecycleEntry{}, err
	}
	return s.beginRecycleLocked(ctx, id, generation, now)
}

func (s *Store) beginRecycleLocked(ctx context.Context, id string, generation int64, now time.Time) (RecycleEntry, error) {
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RecycleEntry{}, err
	}
	defer tx.Rollback()
	entry, err := recycleEntry(ctx, tx, id)
	if err == nil {
		if entry.Generation != generation || entry.Phase != "retaining" && entry.Phase != "retained" {
			return RecycleEntry{}, ErrRecycleChanged
		}
		return entry, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return RecycleEntry{}, err
	}
	if err = chatAvailable(ctx, tx, id); err != nil {
		return RecycleEntry{}, err
	}
	var current int64
	if err = tx.QueryRowContext(ctx, "SELECT generation FROM chats WHERE id=?", id).Scan(&current); err != nil {
		return RecycleEntry{}, err
	}
	if current != generation {
		return RecycleEntry{}, ErrSwitchChanged
	}
	entry = RecycleEntry{ChatID: id, Token: NewID(), Generation: generation, RemovedAt: now.UnixNano(), ExpiresAt: now.Add(30 * 24 * time.Hour).UnixNano(), Phase: "retaining"}
	if _, err = tx.ExecContext(ctx, "INSERT INTO chat_recycle(chat_id,token,generation,removed_at,expires_at,phase) VALUES(?,?,?,?,?,?)", id, entry.Token, generation, entry.RemovedAt, entry.ExpiresAt, entry.Phase); err != nil {
		return RecycleEntry{}, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE chats SET visible=0 WHERE id=?", id); err != nil {
		return RecycleEntry{}, err
	}
	return entry, tx.Commit()
}

// AdvanceRecycle records recoverable host progress. It cannot enter finalization
// or publish a restored chat. Those boundaries have separate policy checks.
func (s *Store) AdvanceRecycle(ctx context.Context, id, token, from, to string, now time.Time) error {
	allowed := from == "retaining" && to == "retained" || from == "retained" && to == "restoring" || from == "restoring" && to == "restored_cleanup"
	if !allowed || token == "" || !validRecycleTime(now) {
		return ErrInvalid
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	result, err := s.db.ExecContext(ctx, "UPDATE chat_recycle SET phase=? WHERE chat_id=? AND token=? AND phase=? AND (?<>'restoring' OR expires_at>?)", to, id, token, from, to, now.UnixNano())
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 1 {
		return err
	}
	entry, err := s.RecycleEntry(ctx, id)
	if err == nil && entry.Token == token && to == "restoring" && entry.ExpiresAt <= now.UnixNano() {
		return ErrRecycleExpired
	}
	return ErrRecycleChanged
}

// PublishRecycleRestore is called after host settings, pins and bus repair.
// It starts no runtime. The host must notify renewed projection demand after
// this commit and keep admission blocked if any preceding repair is unfinished.
func (s *Store) PublishRecycleRestore(ctx context.Context, id, token string, now time.Time) error {
	if token == "" || !validRecycleTime(now) {
		return ErrInvalid
	}
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	entry, err := recycleEntry(ctx, tx, id)
	if err != nil || entry.Token != token || entry.Phase != "restored_cleanup" {
		return ErrRecycleChanged
	}
	if entry.ExpiresAt <= now.UnixNano() {
		return ErrRecycleExpired
	}
	var snapshots bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM recycle_pins WHERE chat_id=?) OR EXISTS(SELECT 1 FROM recycle_native_results WHERE chat_id=?)", id, id).Scan(&snapshots); err != nil {
		return err
	}
	if snapshots {
		return ErrRecycleChanged
	}
	var head, otherHead bool
	if err = tx.QueryRowContext(ctx, `SELECT c.head,EXISTS(SELECT 1 FROM chats other WHERE other.id<>c.id AND other.head=1 AND other.deleting=0 AND COALESCE(NULLIF(other.recipient,''),other.id)=COALESCE(NULLIF(c.recipient,''),c.id)) FROM chats c WHERE c.id=? AND c.deleting=0 AND c.reclaim_pending=0`, id).Scan(&head, &otherHead); err != nil {
		return err
	}
	if head && otherHead {
		return ErrRecycleChanged
	}
	// A historical stage can reclaim a dormant recipient only through explicit
	// Restore and only when no surviving or recycled head still reserves it.
	result, err := tx.ExecContext(ctx, "UPDATE chats SET visible=1,head=?,generation=generation+1 WHERE id=? AND deleting=0 AND reclaim_pending=0 AND generation=?", head || !otherHead, id, entry.Generation)
	if err != nil {
		return err
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return ErrRecycleChanged
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM chat_recycle WHERE chat_id=? AND token=?", id, token); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO chat_restore_notifications(chat_id,generation) VALUES(?,?) ON CONFLICT(chat_id) DO UPDATE SET generation=excluded.generation", id, entry.Generation+1); err != nil {
		return err
	}
	return tx.Commit()
}

// ListRecycleEntries pages durable metadata for recovery without provider work.
func (s *Store) ListRecycleEntries(ctx context.Context, after string, limit int) ([]RecycleEntry, error) {
	if !small(after) || limit < 1 || limit > 100 {
		return nil, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, "SELECT chat_id,token,generation,removed_at,expires_at,phase,pins_saved FROM chat_recycle WHERE chat_id>? ORDER BY chat_id LIMIT ?", after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []RecycleEntry{}
	for rows.Next() {
		var entry RecycleEntry
		if err = rows.Scan(&entry.ChatID, &entry.Token, &entry.Generation, &entry.RemovedAt, &entry.ExpiresAt, &entry.Phase, &entry.PinsSaved); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
