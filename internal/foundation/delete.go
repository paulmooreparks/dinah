package foundation

import (
	"context"
	"database/sql"
	"errors"

	"studio/internal/keylock"
)

var ErrChatDeleting = errors.New("the chat is being deleted; retry deletion")
var deleteLocks keylock.Set

type DeletionIdentity struct {
	ChatID     string `json:"chatId"`
	Generation int64  `json:"generation,string"`
}

type chatQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func chatAvailable(ctx context.Context, q chatQueryer, id string) error {
	var deleting bool
	var visible bool
	if err := q.QueryRowContext(ctx, "SELECT deleting,visible FROM chats WHERE id=?", id).Scan(&deleting, &visible); err != nil {
		return err
	}
	if deleting {
		return ErrChatDeleting
	}
	if !visible {
		return sql.ErrNoRows
	}
	return nil
}

func availableMutation(ctx context.Context, q chatQueryer, id string, result sql.Result) error {
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 0 {
		return nil
	}
	if err = chatAvailable(ctx, q, id); err != nil {
		return err
	}
	return ErrInvalid
}

// ListDeletingChats exposes only stable retry identities, without history or sessions.
func (s *Store) ListDeletingChats(ctx context.Context, after string, limit int) ([]DeletionIdentity, error) {
	if !small(after) || limit < 1 || limit > 100 {
		return nil, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,generation FROM chats WHERE deleting=1 AND id>? ORDER BY id LIMIT ?", after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeletionIdentity{}
	for rows.Next() {
		var id DeletionIdentity
		if err = rows.Scan(&id.ChatID, &id.Generation); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func deleteIdentity(ctx context.Context, q chatQueryer, id string, expected int64) error {
	if err := chatNotRecycled(ctx, q, id); err != nil {
		return err
	}
	var generation int64
	var deleting bool
	if err := q.QueryRowContext(ctx, "SELECT generation,deleting FROM chats WHERE id=?", id).Scan(&generation, &deleting); err != nil {
		return err
	}
	if generation != expected {
		return ErrSwitchChanged
	}
	if !deleting {
		return ErrInvalid
	}
	return nil
}

func (s *Store) beginChatDelete(ctx context.Context, id string, expected int64) error {
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	return s.markChatDeleting(ctx, id, expected)
}

func (s *Store) markChatDeleting(ctx context.Context, id string, expected int64) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var generation int64
	if err = tx.QueryRowContext(ctx, "SELECT generation FROM chats WHERE id=?", id).Scan(&generation); err != nil {
		return err
	}
	if generation != expected {
		return ErrSwitchChanged
	}
	if err = physicalDeletionAllowed(ctx, tx, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE chats SET deleting=1 WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

var deleteStatements = append(append([]string(nil), displayDeleteStatements...), []string{
	"DELETE FROM message_text WHERE (chat_id,seq,kind,chunk_no) IN (SELECT chat_id,seq,kind,chunk_no FROM message_text WHERE chat_id=? ORDER BY seq,kind,chunk_no LIMIT 16)",
	"DELETE FROM message_pictures WHERE (chat_id,seq,position) IN (SELECT chat_id,seq,position FROM message_pictures WHERE chat_id=? ORDER BY seq,position LIMIT 64)",
	"DELETE FROM messages WHERE (chat_id,seq) IN (SELECT chat_id,seq FROM messages WHERE chat_id=? ORDER BY seq LIMIT 64)",
	"DELETE FROM provider_attachment_order WHERE session_id IN (SELECT session_id FROM provider_attachment_order WHERE chat_id=? ORDER BY ordinal LIMIT 64)",
	"DELETE FROM provider_sessions WHERE id IN (SELECT id FROM provider_sessions WHERE chat_id=? ORDER BY id LIMIT 64)",
	"DELETE FROM imported_chat_source_chunks WHERE (chat_id,kind,start_byte) IN (SELECT chat_id,kind,start_byte FROM imported_chat_source_chunks WHERE chat_id=? ORDER BY kind,start_byte LIMIT 16)",
}...)

func (s *Store) deleteChatBatch(ctx context.Context, id string, expected int64, phase int) (int64, error) {
	if phase < 0 || phase >= len(deleteStatements) {
		return 0, ErrInvalid
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err = deleteIdentity(ctx, tx, id, expected); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, deleteStatements[phase], id)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// DeleteChat is the storage-only entry for callers without a live runtime.
func (s *Store) DeleteChat(ctx context.Context, id string, expectedGeneration int64) error {
	return s.deleteChat(ctx, id, expectedGeneration, nil, nil)
}

// DeleteChatWithLifecycle validates normal or retry state before any lifecycle
// effects. drain runs under the chat serializer without a SQL transaction and
// must not reenter serialized methods. Its failure prevents erasure. Completion
// of registered provider runs must not acquire the serializer held by drain.
func (s *Store) DeleteChatWithLifecycle(ctx context.Context, id string, expectedGeneration int64, retry bool, drain func(context.Context) error) error {
	if drain == nil {
		return ErrInvalid
	}
	return s.deleteChat(ctx, id, expectedGeneration, &retry, drain)
}

func (s *Store) excludeChatForDelete(ctx context.Context, id string, expected int64, retry *bool, drain func(context.Context) error) error {
	release := switchLocks.Lock(s.root + "\x00" + id)
	defer release()
	if err := ctx.Err(); err != nil {
		return err
	}
	var generation int64
	var deleting bool
	if err := s.db.QueryRowContext(ctx, "SELECT generation,deleting FROM chats WHERE id=?", id).Scan(&generation, &deleting); err != nil {
		return err
	}
	if generation != expected {
		return ErrSwitchChanged
	}
	if retry != nil && deleting != *retry {
		if deleting {
			return ErrChatDeleting
		}
		return ErrInvalid
	}
	if err := physicalDeletionAllowed(ctx, s.db, id); err != nil {
		return err
	}
	if drain != nil {
		if err := drain(ctx); err != nil {
			return err
		}
	}
	return s.markChatDeleting(ctx, id, expected)
}

func (s *Store) deleteChat(ctx context.Context, id string, expectedGeneration int64, retry *bool, drain func(context.Context) error) error {
	if id == "" || !small(id) || expectedGeneration < 1 {
		return ErrInvalid
	}
	release := deleteLocks.Lock(s.root + "\x00" + id)
	defer release()
	retained, retainedErr := s.needsRetainedDelete(ctx, id)
	if retainedErr != nil && !errors.Is(retainedErr, sql.ErrNoRows) {
		return retainedErr
	}
	if retained {
		return s.retireHistoryChat(ctx, id, expectedGeneration, retry, drain)
	}
	if err := s.excludeChatForDelete(ctx, id, expectedGeneration, retry, drain); err != nil {
		if retry == nil && errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	for phase := range deleteStatements {
		for {
			n, err := s.deleteChatBatch(ctx, id, expectedGeneration, phase)
			if err != nil {
				return err
			}
			if n == 0 {
				break
			}
		}
	}
	return s.finishChatErasure(ctx, id, expectedGeneration)
}

func (s *Store) finishChatErasure(ctx context.Context, id string, expectedGeneration int64) error {
	if err := s.removeChatExports(ctx, id); err != nil {
		return err
	}
	if err := s.removeUnreferencedPictures(ctx); err != nil {
		return err
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = deleteIdentity(ctx, tx, id, expectedGeneration); err != nil {
		return err
	}
	var recipient string
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(recipient,''),id) FROM chats WHERE id=?`, id).Scan(&recipient); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM workspace_continuations WHERE destination=?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM chat_restore_notifications WHERE chat_id=?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM chats WHERE id=?", id); err != nil {
		return err
	}
	// The last physical owner releases imported home-path evidence. Retain only
	// the opaque identity reservation to prevent a later import from stealing it.
	if _, err = tx.ExecContext(ctx, `UPDATE imported_recipient_homes SET workspace='' WHERE recipient=? AND NOT EXISTS(SELECT 1 FROM chats WHERE COALESCE(NULLIF(recipient,''),id)=?)`, recipient, recipient); err != nil {
		return err
	}
	return tx.Commit()
}
