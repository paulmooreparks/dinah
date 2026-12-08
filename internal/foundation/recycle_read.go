package foundation

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
)

// withRetainedRead binds a bounded read to the current retained entry.
// The store's immediate transaction prevents lifecycle changes between the
// authorization and payload lookup, even through another store connection.
// No statement mutates the store. Callers must not invoke external callbacks
// while this transaction is open.
func (s *Store) withRetainedRead(ctx context.Context, id, token string, read func(*sql.Tx) error) error {
	if token == "" {
		return ErrRecycleChanged
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var valid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM chat_recycle r JOIN chats c ON c.id=r.chat_id WHERE r.chat_id=? AND r.token=? AND r.phase='retained' AND c.visible=0 AND c.deleting=0 AND c.generation=r.generation)`, id, token).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return ErrRecycleChanged
	}
	return read(tx)
}

func requireRecycleMessage(ctx context.Context, tx *sql.Tx, key MessageKey) error {
	var present bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM messages WHERE chat_id=? AND seq=?)", key.ChatID, key.Seq).Scan(&present)
	if err == nil && !present {
		return sql.ErrNoRows
	}
	return err
}

// WalkRecycleMessages visits local message metadata in ascending sequence order.
func (s *Store) WalkRecycleMessages(ctx context.Context, chat, token string, through int64, visit func(Message) error) error {
	return s.WalkRecycleMessageRange(ctx, chat, token, 0, through, visit)
}

// WalkRecycleMessageRange visits (after, through], where through=0 means the
// retained tail. Every batch and visitor admission rechecks the bin token.
func (s *Store) WalkRecycleMessageRange(ctx context.Context, chat, token string, after, through int64, visit func(Message) error) error {
	if after < 0 || through < 0 || visit == nil {
		return ErrInvalid
	}
	if err := s.withRetainedRead(ctx, chat, token, func(tx *sql.Tx) error {
		var tail int64
		if err := tx.QueryRowContext(ctx, "SELECT next_seq-1 FROM chats WHERE id=?", chat).Scan(&tail); err != nil {
			return err
		}
		if through == 0 || through > tail {
			through = tail
		}
		return nil
	}); err != nil {
		return err
	}
	for {
		var batch []Message
		err := s.withRetainedRead(ctx, chat, token, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, "SELECT seq,session_id,event_id,role,kind,time,metadata,complete,text_bytes FROM messages WHERE chat_id=? AND seq>? AND seq<=? ORDER BY seq LIMIT 8", chat, after, through)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				m := Message{MessageKey: MessageKey{ChatID: chat}}
				if err := rows.Scan(&m.Seq, &m.SessionID, &m.EventID, &m.Role, &m.Kind, &m.Time, &m.Metadata, &m.Complete, &m.TextBytes); err != nil {
					return err
				}
				batch = append(batch, m)
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			if after < through {
				return io.ErrUnexpectedEOF
			}
			return nil
		}
		for _, m := range batch {
			if m.Seq != after+1 {
				return io.ErrUnexpectedEOF
			}
			if err := s.withRetainedRead(ctx, chat, token, func(*sql.Tx) error { return nil }); err != nil {
				return err
			}
			if err := visit(m); err != nil {
				return err
			}
			after = m.Seq
		}
	}
}

// ReadRecycleText reads at most ChunkBytes of one local typed field.
func (s *Store) ReadRecycleText(ctx context.Context, key MessageKey, token, kind string, offset int64) (out TextRange, err error) {
	err = s.withRetainedRead(ctx, key.ChatID, token, func(tx *sql.Tx) error {
		if err := requireRecycleMessage(ctx, tx, key); err != nil {
			return err
		}
		out, err = readTextQuery(ctx, tx, key, kind, offset, true, true)
		if err != nil {
			return err
		}
		if kind == "text" {
			var expected int64
			if err := tx.QueryRowContext(ctx, "SELECT text_bytes FROM messages WHERE chat_id=? AND seq=?", key.ChatID, key.Seq).Scan(&expected); err != nil {
				return err
			}
			if out.Next > expected || out.Done && out.Next != expected {
				return io.ErrUnexpectedEOF
			}
		}
		return nil
	})
	return out, err
}

// WriteRecycleText streams bounded ranges, rechecking the token on every read.
// The caller verifies the exact bytes against the expected source field.
func (s *Store) WriteRecycleText(ctx context.Context, key MessageKey, token, kind string, sink io.Writer) error {
	if sink == nil {
		return ErrInvalid
	}
	var offset int64
	for {
		part, err := s.ReadRecycleText(ctx, key, token, kind, offset)
		if err != nil {
			return err
		}
		n, err := io.WriteString(sink, part.Text)
		if err != nil {
			return err
		}
		if n != len(part.Text) {
			return io.ErrShortWrite
		}
		if part.Done {
			return nil
		}
		if part.Next <= offset {
			return ErrInvalid
		}
		offset = part.Next
	}
}

func (s *Store) RecycleContentKinds(ctx context.Context, key MessageKey, token string) (out []string, err error) {
	err = s.withRetainedRead(ctx, key.ChatID, token, func(tx *sql.Tx) error {
		if err := requireRecycleMessage(ctx, tx, key); err != nil {
			return err
		}
		out, err = contentKindsQuery(ctx, tx, key)
		return err
	})
	return out, err
}

// RecyclePictures returns up to 32 ordered occurrences, including duplicates.
// The first page uses after=-1.
func (s *Store) RecyclePictures(ctx context.Context, key MessageKey, token string, after int64) (out []Picture, err error) {
	if after < -1 {
		return nil, ErrInvalid
	}
	err = s.withRetainedRead(ctx, key.ChatID, token, func(tx *sql.Tx) error {
		if err := requireRecycleMessage(ctx, tx, key); err != nil {
			return err
		}
		out, err = picturesQuery(ctx, tx, key, after)
		return err
	})
	return out, err
}

// OpenRecyclePicture opens the referenced payload read-only. The caller owns
// the returned handle and must close it and verify streamed bytes against hash.
// The token is checked at open; the returned handle has its ordinary file lifetime.
func (s *Store) OpenRecyclePicture(ctx context.Context, key MessageKey, token, hash string) (out *os.File, err error) {
	err = s.withRetainedRead(ctx, key.ChatID, token, func(tx *sql.Tx) error {
		if err := requireRecycleMessage(ctx, tx, key); err != nil {
			return err
		}
		out, err = s.openPictureQuery(ctx, tx, key, hash)
		return err
	})
	if err != nil && out != nil {
		err = errors.Join(err, out.Close())
		out = nil
	}
	return out, err
}
