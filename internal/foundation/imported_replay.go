package foundation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Only short, plain histories can be recovered. A longer or richer conversation
// keeps its saved rows and incomplete status until an appropriate reader exists.
const ReplayRowLimit = 128
const ReplayByteLimit = 256 << 10
const replayCompletedEvent = "native-load-recovery-completed-v1"

type ReplayText struct{ Role, Text string }
type ImportedReplay struct {
	chat, session, native, provider string
	generation, next                int64
}

type importedMetadataReader struct {
	ctx    context.Context
	store  *Store
	chatID string
	offset int64
	buf    []byte
	done   bool
	err    error
}

func (r *importedMetadataReader) Read(p []byte) (int, error) {
	if len(r.buf) == 0 {
		if r.done {
			return 0, io.EOF
		}
		part, err := r.store.ReadImportedChatSourceMetadata(r.ctx, r.chatID, "chat", r.offset)
		if err != nil {
			r.err = err
			return 0, err
		}
		r.offset = part.Next
		r.done = part.Done
		r.buf = part.Bytes
		if len(r.buf) == 0 {
			if r.done {
				return 0, io.EOF
			}
			r.err = io.ErrNoProgress
			return 0, io.ErrNoProgress
		}
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

// readImportedSourceHistory reads what a chat's source metadata says about its
// history, inline or streamed in chunks, through the product's registered
// reader. Metadata the reader cannot read, or no reader, returns ok=false
// with a nil error so callers fail closed; storage and context errors are
// returned.
func (s *Store) readImportedSourceHistory(ctx context.Context, id string, source OfflineChatSource) (ev ImportedSourceHistory, ok bool, err error) {
	reader := registeredImportedSourceReader()
	if source.LegacyMetadataBytes == 0 || reader == nil {
		return ev, false, nil
	}
	if len(source.LegacyMetadata) > 0 {
		ev, ok = reader.History(bytes.NewReader(source.LegacyMetadata))
		return ev, ok, nil
	}
	r := &importedMetadataReader{ctx: ctx, store: s, chatID: id}
	ev, ok = reader.History(r)
	if r.err != nil {
		return ev, false, r.err
	}
	return ev, ok, nil
}

func (s *Store) ImportedHistoryIncomplete(ctx context.Context, id string) (bool, error) {
	source, found, err := s.ImportedChatSource(ctx, id)
	if err != nil || !found {
		return false, err
	}
	evidence, ok, err := s.readImportedSourceHistory(ctx, id, source)
	if err != nil {
		return false, err
	}
	if !ok || evidence.Complete == nil {
		return true, nil
	}
	if *evidence.Complete {
		return false, nil
	}
	var done bool
	err = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM messages WHERE chat_id=? AND event_id=?)", id, replayCompletedEvent).Scan(&done)
	return !done, err
}

// BeginImportedReplay binds recovery to the saved attachment and the row fence
// observed before the load. A continuation or an ordinary chat is ineligible.
func (s *Store) BeginImportedReplay(ctx context.Context, id, session, native, provider string, generation int64) (*ImportedReplay, error) {
	source, found, err := s.ImportedChatSource(ctx, id)
	if err != nil || !found {
		return nil, err
	}
	ev, ok, err := s.readImportedSourceHistory(ctx, id, source)
	if err != nil {
		return nil, err
	}
	if !ok || ev.Complete == nil || *ev.Complete || ev.Deleted || source.InlineParentCount != 0 || ev.Continued || ev.NativeID != native || ev.Provider != provider {
		return nil, nil
	}
	r := &ImportedReplay{chat: id, session: session, native: native, provider: provider, generation: generation}
	err = s.db.QueryRowContext(ctx, replayFence, id, session, native, provider, generation).Scan(&r.next)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if r.next <= 1 || r.next > ReplayRowLimit {
		return nil, nil
	}
	return r, err
}

const replayFence = `SELECT c.next_seq FROM chats c JOIN provider_sessions p ON p.id=c.active_session WHERE c.id=? AND p.id=? AND p.native_id=? AND p.provider=? AND c.generation=? AND p.chat_id=c.id AND p.state='active' AND c.visible=1 AND c.head=1 AND c.deleting=0 AND NOT EXISTS(SELECT 1 FROM workspace_continuations WHERE destination=c.id OR source=c.id) AND NOT EXISTS(SELECT 1 FROM messages WHERE chat_id=c.id AND event_id='native-load-recovery-completed-v1')`

// CompleteImportedReplay compares every saved row inside the same transaction
// that appends the new suffix. Imported picture occurrences remain on their
// original immutable rows. No timestamps or native identities are invented.
func (s *Store) CompleteImportedReplay(ctx context.Context, r *ImportedReplay, rows []ReplayText) (bool, error) {
	if r == nil || len(rows) > ReplayRowLimit || int64(len(rows)) < r.next || rows[len(rows)-1].Role != "agent" {
		return false, nil
	}
	seenPrompts := map[string]bool{}
	total := 0
	for i, m := range rows {
		want := "you"
		if i%2 == 1 {
			want = "agent"
		}
		if m.Role == "you" {
			if seenPrompts[m.Text] || strings.TrimSpace(m.Text) == "" {
				return false, nil
			}
			seenPrompts[m.Text] = true
		}
		total += len(m.Text)
		if m.Role != want || m.Text == "" || total > ReplayByteLimit {
			return false, nil
		}
	}
	if rows[r.next-2].Role != "you" {
		return false, nil
	}
	source := registeredImportedSourceReader()
	if source == nil {
		return false, nil
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var next int64
	err = tx.QueryRowContext(ctx, replayFence, r.chat, r.session, r.native, r.provider, r.generation).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if next != r.next {
		return false, nil
	}
	for seq := int64(1); seq < next; seq++ {
		m := rows[seq-1]
		var role, event string
		var meta []byte
		var n int
		err = tx.QueryRowContext(ctx, `SELECT role,event_id,metadata,text_bytes FROM messages WHERE chat_id=? AND seq=? AND session_id=? AND complete=1 AND kind='text' AND NOT EXISTS(SELECT 1 FROM message_text WHERE chat_id=? AND seq=? AND kind<>'text')`, r.chat, seq, r.session, r.chat, seq).Scan(&role, &event, &meta, &n)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !source.Message(meta, event, seq-1) || role != m.Role || n != len(m.Text) {
			return false, nil
		}
		chunks, err := tx.QueryContext(ctx, "SELECT start_byte,bytes FROM message_text WHERE chat_id=? AND seq=? AND kind='text' ORDER BY chunk_no", r.chat, seq)
		if err != nil {
			return false, err
		}
		offset := 0
		for chunks.Next() {
			var start int
			var b []byte
			if err := chunks.Scan(&start, &b); err != nil {
				chunks.Close()
				return false, err
			}
			if start != offset || !strings.HasPrefix(m.Text[offset:], string(b)) {
				chunks.Close()
				return false, nil
			}
			offset += len(b)
		}
		err = chunks.Err()
		chunks.Close()
		if err != nil {
			return false, err
		}
		if offset != n {
			return false, nil
		}
	}
	if err := s.verifyRecoveryPictures(ctx, tx, r.chat); err != nil {
		return false, err
	}
	for seq := next; seq <= int64(len(rows)); seq++ {
		row := rows[seq-1]
		event := fmt.Sprintf("native-load-recovery-%d-%x", seq, sha256.Sum256([]byte(row.Text)))
		if seq == int64(len(rows)) {
			event = replayCompletedEvent
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO messages(chat_id,seq,session_id,event_id,role,kind,time,metadata,complete,text_bytes) VALUES(?,?,?,?,?,'text','',?,1,?)`, r.chat, seq, r.session, event, row.Role, []byte(`{"source":"native-session-load"}`), len(row.Text))
		if err != nil {
			return false, err
		}
		key := MessageKey{r.chat, seq}
		if _, _, err = consumeImportText(ctx, tx, key, "text", strings.NewReader(row.Text), false); err != nil {
			return false, err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE chats SET next_seq=? WHERE id=?", len(rows)+1, r.chat); err != nil {
		return false, err
	}
	for seq := next; seq <= int64(len(rows)); seq++ {
		if err = s.projectDisplayRaw(ctx, tx, MessageKey{r.chat, seq}); err != nil {
			return false, err
		}
	}
	if err = tx.Commit(); err == nil {
		s.wakeDisplay()
		return true, nil
	}
	return false, err
}

// Verify the surviving picture references and content before marking a partial
// import complete. Data stays on disk and repeated content is hashed once.
func (s *Store) verifyRecoveryPictures(ctx context.Context, tx *sql.Tx, chat string) error {
	rows, err := tx.QueryContext(ctx, "SELECT seq,position,picture_hash FROM message_pictures WHERE chat_id=? ORDER BY seq,position", chat)
	if err != nil {
		return err
	}
	type ref struct {
		seq  int64
		hash string
	}
	var refs []ref
	seen := map[string]bool{}
	var last int64
	pos := 0
	for rows.Next() {
		var seq int64
		var at int
		var hash string
		if err := rows.Scan(&seq, &at, &hash); err != nil {
			rows.Close()
			return err
		}
		if seq != last {
			last = seq
			pos = 0
		}
		if at != pos {
			rows.Close()
			return errors.New("imported picture positions are incomplete")
		}
		pos++
		if !seen[hash] {
			seen[hash] = true
			refs = append(refs, ref{seq, hash})
			if len(refs) > ReplayRowLimit {
				rows.Close()
				return errors.New("picture verification limit reached")
			}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	const verificationBytes = int64(32 << 20)
	var used int64
	for _, r := range refs {
		f, err := s.openPictureQuery(ctx, tx, MessageKey{chat, r.seq}, r.hash)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(f, verificationBytes-used+1))
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		used += n
		if used > verificationBytes || fmt.Sprintf("%x", h.Sum(nil)) != r.hash {
			return errors.New("imported picture could not be verified")
		}
	}
	return nil
}
