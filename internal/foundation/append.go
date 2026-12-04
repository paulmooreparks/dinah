package foundation

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"time"
	"unicode/utf8"
)

// AppendMessage publishes one event as one message. Partial committed chunks
// remain marked incomplete after a reader error; reusing that identity refuses.
func (s *Store) AppendMessage(ctx context.Context, in MessageInput) (MessageKey, error) {
	key, complete, err := s.StartMessage(ctx, in)
	if err != nil || complete {
		return key, err
	}
	kinds := []string{}
	if in.Text != nil {
		kinds = append(kinds, "text")
	}
	for kind := range in.Content {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		reader := in.Text
		if kind != "text" {
			reader = in.Content[kind]
		}
		if err = s.AppendToMessage(ctx, key, kind, reader); err != nil {
			return key, err
		}
	}
	return key, s.CompleteMessage(ctx, key)
}
func (s *Store) AppendToMessage(ctx context.Context, key MessageKey, kind string, reader io.Reader) error {
	if reader == nil || kind == "" || len(kind) > 64 {
		return ErrInvalid
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	if err := chatWritable(ctx, s.db, key.ChatID); err != nil {
		return err
	}
	var known int
	err := s.db.QueryRowContext(ctx, "SELECT 1 FROM message_text WHERE chat_id=? AND seq=? AND kind=? LIMIT 1", key.ChatID, key.Seq, kind).Scan(&known)
	if errors.Is(err, sql.ErrNoRows) {
		kinds, e := s.ContentKinds(ctx, key)
		if e != nil {
			return e
		}
		if len(kinds) >= 17 {
			return ErrInvalid
		}
	} else if err != nil {
		return err
	}
	var complete bool
	if err := s.db.QueryRowContext(ctx, "SELECT complete FROM messages WHERE chat_id=? AND seq=?", key.ChatID, key.Seq).Scan(&complete); err != nil {
		return err
	}
	if complete {
		return errors.New("completed message is immutable")
	}
	return s.appendChunks(ctx, key, kind, reader)
}
func (s *Store) CompleteMessage(ctx context.Context, key MessageKey) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	if err := chatWritable(ctx, s.db, key.ChatID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE messages SET complete=1 WHERE chat_id=? AND seq=? AND EXISTS(SELECT 1 FROM chats WHERE id=? AND deleting=0)", key.ChatID, key.Seq, key.ChatID)
	if err != nil {
		return err
	}
	if err = availableMutation(ctx, tx, key.ChatID, result); err != nil {
		return err
	}
	return s.commitDisplayRaw(ctx, tx, key)
}
func (s *Store) StartMessage(ctx context.Context, in MessageInput) (MessageKey, bool, error) {
	if in.Time == "" {
		in.Time = time.Now().UTC().Format(time.RFC3339Nano)
	}
	key := MessageKey{ChatID: in.ChatID}
	if in.ChatID == "" || in.SessionID == "" || in.EventID == "" || in.Role == "" || !small(in.ChatID) || !small(in.SessionID) || !small(in.EventID) || !small(in.Role) || !small(in.Kind) || !small(in.Time) || len(in.Metadata) > MetadataBytes || len(in.Content) > 16 {
		return key, false, ErrInvalid
	}
	if len(in.Metadata) == 0 {
		in.Metadata = json.RawMessage(`{}`)
	}
	if !json.Valid(in.Metadata) {
		return key, false, ErrInvalid
	}
	kinds := make([]string, 0, len(in.Content)+1)
	if in.Text != nil {
		kinds = append(kinds, "text")
	}
	for kind, reader := range in.Content {
		if kind == "" || kind == "text" || len(kind) > 64 || reader == nil {
			return key, false, ErrInvalid
		}
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return key, false, err
	}
	defer tx.Rollback()
	if err = chatWritable(ctx, tx, in.ChatID); err != nil {
		return key, false, err
	}
	var existingChat string
	var complete bool
	err = tx.QueryRowContext(ctx, "SELECT chat_id,seq,complete FROM messages WHERE session_id=? AND event_id=?", in.SessionID, in.EventID).Scan(&existingChat, &key.Seq, &complete)
	if err == nil {
		if existingChat != in.ChatID {
			return key, false, ErrInvalid
		}
		if !complete {
			return key, false, ErrIncompleteReplay
		}
		return key, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return key, false, err
	}
	var sessionChat string
	if err = tx.QueryRowContext(ctx, "SELECT chat_id FROM provider_sessions WHERE id=?", in.SessionID).Scan(&sessionChat); err != nil {
		return key, false, err
	}
	if sessionChat != in.ChatID {
		return key, false, ErrInvalid
	}
	at, parseErr := time.Parse(time.RFC3339Nano, in.Time)
	if parseErr != nil {
		return key, false, ErrInvalid
	}
	if err = tx.QueryRowContext(ctx, "UPDATE chats SET next_seq=next_seq+1,updated_at=MAX(updated_at,?) WHERE id=? RETURNING next_seq-1", at.UnixMicro(), in.ChatID).Scan(&key.Seq); err != nil {
		return key, false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO messages(chat_id,seq,session_id,event_id,role,kind,time,metadata) VALUES(?,?,?,?,?,?,?,?)", key.ChatID, key.Seq, in.SessionID, in.EventID, in.Role, in.Kind, in.Time, []byte(in.Metadata)); err != nil {
		return key, false, err
	}
	if err = s.commitDisplayRaw(ctx, tx, key); err != nil {
		return key, false, err
	}
	return key, false, nil
}

func (s *Store) appendChunks(ctx context.Context, key MessageKey, kind string, input io.Reader) error {
	reader := bufio.NewReaderSize(input, ChunkBytes)
	var ordinal, offset int64
	if err := s.db.QueryRowContext(ctx, "SELECT COALESCE(max(chunk_no)+1,0),COALESCE(max(start_byte+length(bytes)),0) FROM message_text WHERE chat_id=? AND seq=? AND kind=?", key.ChatID, key.Seq, kind).Scan(&ordinal, &offset); err != nil {
		return err
	}
	for {
		batch := make([][]byte, 0, 16)
		done := false
		for len(batch) < 16 {
			if err := ctx.Err(); err != nil {
				return err
			}
			data, err := reader.Peek(ChunkBytes)
			if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
				return err
			}
			if len(data) == 0 {
				done = true
				break
			}
			n := len(data)
			if n == ChunkBytes {
				for n > 0 && !utf8.Valid(data[:n]) && len(data)-n < utf8.UTFMax {
					n--
				}
			}
			if !utf8.Valid(data[:n]) || n == 0 {
				return errors.New("message content is not UTF-8")
			}
			batch = append(batch, append([]byte(nil), data[:n]...))
			if _, err = reader.Discard(n); err != nil {
				return err
			}
		}
		if len(batch) == 0 {
			return nil
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err = chatAvailable(ctx, tx, key.ChatID); err != nil {
			tx.Rollback()
			return err
		}
		for _, data := range batch {
			if _, err = tx.ExecContext(ctx, "INSERT INTO message_text VALUES(?,?,?,?,?,?)", key.ChatID, key.Seq, kind, ordinal, offset, data); err != nil {
				tx.Rollback()
				return err
			}
			offset += int64(len(data))
			ordinal++
		}
		if kind == "text" {
			if _, err = tx.ExecContext(ctx, "UPDATE messages SET text_bytes=? WHERE chat_id=? AND seq=?", offset, key.ChatID, key.Seq); err != nil {
				tx.Rollback()
				return err
			}
		}
		if err = s.commitDisplayRaw(ctx, tx, key); err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}
