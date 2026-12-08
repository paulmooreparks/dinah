package foundation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"unicode/utf8"
)

func (s *Store) ListChats(ctx context.Context, after string, limit int) ([]Chat, error) {
	if limit < 1 || limit > 100 {
		return nil, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,workspace,title,active_session,generation,updated_at,head,EXISTS(SELECT 1 FROM imported_unavailable_history u WHERE u.chat_id=chats.id) FROM chats WHERE deleting=0 AND visible=1 AND id>? ORDER BY id LIMIT ?", after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		var c Chat
		var at int64
		if err = rows.Scan(&c.ID, &c.Workspace, &c.Title, &c.ActiveSessionID, &c.Generation, &at, &c.Head, &c.HistoryUnavailable); err != nil {
			return nil, err
		}
		c.UpdatedAt = formatChatActivity(at)
		out = append(out, c)
	}
	return out, rows.Err()
}
func (s *Store) Chat(ctx context.Context, id string) (Chat, error) {
	var c Chat
	var at int64
	var deleting bool
	err := s.db.QueryRowContext(ctx, "SELECT id,workspace,title,active_session,generation,updated_at,deleting,head,EXISTS(SELECT 1 FROM imported_unavailable_history u WHERE u.chat_id=chats.id) FROM chats WHERE id=? AND visible=1", id).Scan(&c.ID, &c.Workspace, &c.Title, &c.ActiveSessionID, &c.Generation, &at, &deleting, &c.Head, &c.HistoryUnavailable)
	if err == nil && deleting {
		return Chat{}, ErrChatDeleting
	}
	c.UpdatedAt = formatChatActivity(at)
	return c, err
}
func (s *Store) Session(ctx context.Context, id string) (ProviderSession, error) {
	var p ProviderSession
	err := s.db.QueryRowContext(ctx, "SELECT id,chat_id,provider,native_id,model,options FROM provider_sessions WHERE id=?", id).Scan(&p.ID, &p.ChatID, &p.Provider, &p.NativeID, &p.Model, &p.Options)
	if err == nil {
		err = chatAvailable(ctx, s.db, p.ChatID)
	}
	if err != nil {
		return ProviderSession{}, err
	}
	return p, err
}

type PromptReference struct {
	Seq   int64 `json:"seq,string"`
	Bytes int64 `json:"bytes,string"`
}

// ReadPrompts returns bounded identities without reading prompt bodies.
func (s *Store) ReadPrompts(ctx context.Context, chat string, cursor int64, newer bool) ([]PromptReference, error) {
	if err := chatAvailable(ctx, s.db, chat); err != nil {
		return nil, err
	}
	if cursor < 0 {
		return nil, ErrInvalid
	}
	comparison, order := "<", "DESC"
	if newer {
		comparison, order = ">", "ASC"
	} else if cursor == 0 {
		cursor = 1<<63 - 1
	}
	rows, err := s.db.QueryContext(ctx, "SELECT seq,text_bytes FROM messages WHERE chat_id=? AND role='you' AND seq"+comparison+"? ORDER BY seq "+order+" LIMIT 32", chat, cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PromptReference{}
	for rows.Next() {
		var ref PromptReference
		if err = rows.Scan(&ref.Seq, &ref.Bytes); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}
func (s *Store) ReadMessages(ctx context.Context, chat string, before int64, limit int) (Page, error) {
	return s.readMessages(ctx, chat, before, limit, false)
}

func (s *Store) readMessages(ctx context.Context, chat string, before int64, limit int, retained bool) (Page, error) {
	out := Page{Messages: []Message{}}
	if !retained {
		if err := chatAvailable(ctx, s.db, chat); err != nil {
			return out, err
		}
	}
	if limit < 1 || limit > 64 || before < 0 {
		return out, ErrInvalid
	}
	if before == 0 {
		before = 1<<63 - 1
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.seq,m.session_id,m.event_id,m.role,m.kind,m.time,m.metadata,m.complete,m.text_bytes,COALESCE((SELECT substr(t.bytes,1,2048) FROM message_text t WHERE t.chat_id=m.chat_id AND t.seq=m.seq AND t.kind='text' AND t.chunk_no=0),X'') FROM messages m WHERE m.chat_id=? AND m.seq<? ORDER BY m.seq DESC LIMIT ?`, chat, before, limit+1)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	size := 128
	for rows.Next() {
		var m Message
		var preview []byte
		m.ChatID = chat
		if err = rows.Scan(&m.Seq, &m.SessionID, &m.EventID, &m.Role, &m.Kind, &m.Time, &m.Metadata, &m.Complete, &m.TextBytes, &preview); err != nil {
			return out, err
		}
		for !utf8.Valid(preview) {
			preview = preview[:len(preview)-1]
		}
		m.Text = string(preview)
		encoded, e := json.Marshal(m)
		if e != nil {
			return out, e
		}
		if len(out.Messages) == limit || size+len(encoded)+1 > 256<<10 {
			out.HasBefore = true
			break
		}
		size += len(encoded) + 1
		out.Messages = append(out.Messages, m)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	slices.Reverse(out.Messages)
	if len(out.Messages) > 0 {
		out.Before = out.Messages[0].Seq
	}
	return out, nil
}

func (s *Store) ReadText(ctx context.Context, key MessageKey, kind string, offset int64) (TextRange, error) {
	return s.readText(ctx, key, kind, offset, false)
}

func (s *Store) readText(ctx context.Context, key MessageKey, kind string, offset int64, retained bool) (TextRange, error) {
	return readTextQuery(ctx, s.db, key, kind, offset, retained, false)
}

type readQueryer interface {
	chatQueryer
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readTextQuery(ctx context.Context, q readQueryer, key MessageKey, kind string, offset int64, retained, strict bool) (TextRange, error) {
	out := TextRange{Next: offset}
	if offset < 0 || kind == "" {
		return out, ErrInvalid
	}
	// start_byte makes byte-offset reads indexed despite scalar-safe chunk sizes.
	// A left join returns the exclusion flag even for a chat with no remaining
	// chunks. The text range and exclusion share one bounded ordered query.
	rows, err := q.QueryContext(ctx, `SELECT c.deleting,c.visible,t.start_byte,t.bytes FROM chats c LEFT JOIN message_text t ON t.chat_id=c.id AND t.seq=? AND t.kind=? AND c.deleting=0 AND t.start_byte>=COALESCE((SELECT max(start_byte) FROM message_text WHERE chat_id=c.id AND seq=? AND kind=? AND start_byte<=?),0) WHERE c.id=? ORDER BY t.start_byte`, key.Seq, kind, key.Seq, kind, offset, key.ChatID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	buffer := make([]byte, 0, ChunkBytes)
	more := false
	for rows.Next() {
		var startValue sql.NullInt64
		var deleting bool
		var visible bool
		var data []byte
		if err = rows.Scan(&deleting, &visible, &startValue, &data); err != nil {
			return out, err
		}
		if deleting {
			return out, ErrChatDeleting
		}
		if !visible && !retained {
			return out, sql.ErrNoRows
		}
		if !startValue.Valid {
			continue
		}
		start := startValue.Int64
		if strict && (start > offset || !utf8.Valid(data)) {
			return out, io.ErrUnexpectedEOF
		}
		if offset > start+int64(len(data)) {
			continue
		}
		skip := int64(0)
		if offset > start {
			skip = offset - start
		}
		if skip > int64(len(data)) {
			return out, ErrInvalid
		}
		data = data[skip:]
		if len(data) > 0 && !utf8.RuneStart(data[0]) {
			return out, ErrInvalid
		}
		space := ChunkBytes - len(buffer)
		if len(data) > space {
			data = data[:space]
			for len(data) > 0 && !utf8.Valid(data) {
				data = data[:len(data)-1]
			}
			more = true
		}
		buffer = append(buffer, data...)
		offset = start + skip + int64(len(data))
		if more {
			break
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	out.Text = string(buffer)
	out.Next = offset
	out.Done = !more
	return out, nil
}

// WalkMessages closes each bounded metadata query before invoking the visitor.
func (s *Store) WalkMessages(ctx context.Context, chat string, through int64, visit func(Message) error) error {
	return s.WalkMessageRange(ctx, chat, 0, through, visit)
}

func (s *Store) WalkMessageRange(ctx context.Context, chat string, after, through int64, visit func(Message) error) error {
	return s.walkMessageRange(ctx, chat, after, through, visit, false)
}

func (s *Store) walkMessageRange(ctx context.Context, chat string, after, through int64, visit func(Message) error, retained bool) error {
	if !retained {
		if err := chatAvailable(ctx, s.db, chat); err != nil {
			return err
		}
	}
	if through == 0 {
		if err := s.db.QueryRowContext(ctx, "SELECT next_seq-1 FROM chats WHERE id=?", chat).Scan(&through); err != nil {
			return err
		}
	}
	for {
		if !retained {
			if err := chatAvailable(ctx, s.db, chat); err != nil {
				return err
			}
		}
		rows, err := s.db.QueryContext(ctx, "SELECT seq,session_id,event_id,role,kind,time,metadata,complete,text_bytes FROM messages WHERE chat_id=? AND seq>? AND seq<=? ORDER BY seq LIMIT 8", chat, after, through)
		if err != nil {
			return err
		}
		var batch []Message
		for rows.Next() {
			m := Message{MessageKey: MessageKey{ChatID: chat}}
			if err = rows.Scan(&m.Seq, &m.SessionID, &m.EventID, &m.Role, &m.Kind, &m.Time, &m.Metadata, &m.Complete, &m.TextBytes); err != nil {
				break
			}
			batch = append(batch, m)
		}
		if err = errors.Join(err, rows.Err(), rows.Close()); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, m := range batch {
			if err = visit(m); err != nil {
				return err
			}
			after = m.Seq
		}
	}
}

// WriteText streams one typed field without holding a cursor across sink calls.
func (s *Store) WriteText(ctx context.Context, key MessageKey, kind string, sink io.Writer) error {
	return s.writeText(ctx, key, kind, sink, false)
}

func (s *Store) writeText(ctx context.Context, key MessageKey, kind string, sink io.Writer, retained bool) error {
	if !retained {
		if err := chatAvailable(ctx, s.db, key.ChatID); err != nil {
			return err
		}
	}
	var through int64
	err := s.db.QueryRowContext(ctx, "SELECT start_byte+length(bytes) FROM message_text WHERE chat_id=? AND seq=? AND kind=? ORDER BY chunk_no DESC LIMIT 1", key.ChatID, key.Seq, kind).Scan(&through)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var offset int64
	for offset < through {
		part, err := s.readText(ctx, key, kind, offset, retained)
		if err != nil {
			return err
		}
		text := part.Text
		if int64(len(text)) > through-offset {
			text = text[:through-offset]
		}
		if _, err = io.WriteString(sink, text); err != nil {
			return err
		}
		if part.Done {
			return nil
		}
		offset = part.Next
	}
	return nil
}

func (s *Store) ContentKinds(ctx context.Context, key MessageKey) ([]string, error) {
	return s.contentKinds(ctx, key, false)
}

func (s *Store) contentKinds(ctx context.Context, key MessageKey, retained bool) ([]string, error) {
	if !retained {
		if err := chatAvailable(ctx, s.db, key.ChatID); err != nil {
			return nil, err
		}
	}
	return contentKindsQuery(ctx, s.db, key)
}

func contentKindsQuery(ctx context.Context, q readQueryer, key MessageKey) ([]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT kind FROM message_text WHERE chat_id=? AND seq=? GROUP BY kind ORDER BY kind LIMIT 18", key.ChatID, key.Seq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var kind string
		if err = rows.Scan(&kind); err != nil {
			return nil, err
		}
		out = append(out, kind)
	}
	if len(out) > 17 {
		return nil, ErrInvalid
	}
	return out, rows.Err()
}

// WriteMarkdown holds no database cursor while calling the destination writer.
func (s *Store) WriteMarkdown(ctx context.Context, chat string, through int64, sink io.Writer) error {
	return s.WalkMessages(ctx, chat, through, func(m Message) error {
		if _, err := fmt.Fprintf(sink, "## %s\n\n", m.Role); err != nil {
			return err
		}
		if err := s.WriteText(ctx, m.MessageKey, "text", sink); err != nil {
			return err
		}
		_, err := io.WriteString(sink, "\n\n")
		return err
	})
}
