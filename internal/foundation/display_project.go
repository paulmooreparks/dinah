package foundation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"studio/internal/providers"
)

type displayVersion struct {
	Source, Item, Base, Bytes, BodyOffset, Start, End int64
	Session, Role, Kind, Time                         string
	Metadata                                          []byte
	Separator, Include, Terminal                      bool
	Title, Status, Command, ToolID                    string
}

type displayMetadata struct {
	HostTurn    json.RawMessage `json:"hostTurn"`
	NativeTurn  string          `json:"nativeTurn"`
	NativeItem  string          `json:"nativeItem"`
	Operation   string          `json:"operation"`
	ToolID      string          `json:"toolId"`
	ToolTitle   string          `json:"toolTitle"`
	ToolStatus  string          `json:"toolStatus"`
	ToolMode    string          `json:"toolMode"`
	UpdateKind  string          `json:"updateKind"`
	HeaderBytes *int64          `json:"headerBytes"`
}

const displayVersionColumns = `source_seq,item_seq,session_id,role,kind,time,metadata,base_seq,text_bytes,body_offset,output_start,output_end,separator,include_body,terminal,title,status,command,tool_id`

func scanDisplayVersion(row interface{ Scan(...any) error }) (v displayVersion, err error) {
	err = row.Scan(&v.Source, &v.Item, &v.Session, &v.Role, &v.Kind, &v.Time, &v.Metadata, &v.Base, &v.Bytes, &v.BodyOffset, &v.Start, &v.End, &v.Separator, &v.Include, &v.Terminal, &v.Title, &v.Status, &v.Command, &v.ToolID)
	return
}

func displayTyped(ctx context.Context, tx *sql.Tx, key MessageKey, kind string) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT bytes FROM message_text WHERE chat_id=? AND seq=? AND kind=? ORDER BY chunk_no LIMIT 8193`, key.ChatID, key.Seq, kind)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var part []byte
		if err = rows.Scan(&part); err != nil {
			return "", err
		}
		if b.Len()+len(part) > MetadataBytes {
			return "", nil
		}
		b.Write(part)
	}
	return b.String(), rows.Err()
}

func displayIdentity(m Message, meta displayMetadata, toolID string) string {
	var turn string
	if len(meta.HostTurn) > 0 {
		turn = string(meta.HostTurn)
		if strings.HasPrefix(turn, `"`) {
			if json.Unmarshal(meta.HostTurn, &turn) != nil {
				return fmt.Sprint("raw:", m.Seq)
			}
		}
		if _, err := strconv.ParseUint(turn, 10, 64); err != nil {
			return fmt.Sprint("raw:", m.Seq)
		}
	}
	var parts []string
	if m.Role == "tool" && turn != "" && toolID != "" {
		parts = []string{"tool", m.SessionID, turn, toolID}
	}
	if (m.Role == "agent" || m.Role == "thought") && turn != "" && meta.NativeTurn != "" && meta.NativeItem != "" && (meta.Operation == "append" || meta.Operation == "snapshot-correction") {
		parts = []string{m.Role, m.SessionID, turn, meta.NativeTurn, meta.NativeItem}
	}
	if parts != nil {
		encoded, _ := json.Marshal(parts)
		if len(encoded) <= MetadataBytes {
			return string(encoded)
		}
	}
	return fmt.Sprint("raw:", m.Seq)
}

// projectDisplayRaw runs inside the successful raw write transaction. A
// savepoint isolates a chat's derived failure without discarding captured data.
func (s *Store) projectDisplayRaw(ctx context.Context, tx *sql.Tx, key MessageKey) error {
	if !s.display.enabled.Load() {
		return nil
	}
	demand, demandErr := historyProjectionDemand(ctx, tx, key.ChatID)
	if demandErr != nil {
		_, err := tx.ExecContext(ctx, `INSERT INTO display_state(chat_id,error,pending) VALUES(?,'Display reconstruction failed. Raw history and export remain available.',0) ON CONFLICT(chat_id) DO UPDATE SET error=excluded.error,pending=0`, key.ChatID)
		return err
	}
	if !demand.Eligible || key.Seq > demand.Through {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO display_state(chat_id) VALUES(?)`, key.ChatID); err != nil {
		return err
	}
	var through int64
	var failure string
	if err := tx.QueryRowContext(ctx, `SELECT through_seq,error FROM display_state WHERE chat_id=?`, key.ChatID).Scan(&through, &failure); err != nil {
		return err
	}
	if key.Seq < through {
		through = key.Seq - 1
		if _, err := tx.ExecContext(ctx, `UPDATE display_state SET through_seq=?,pending=1 WHERE chat_id=?`, through, key.ChatID); err != nil {
			return err
		}
	}
	if failure != "" || key.Seq > through+1 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT display_projection`); err != nil {
		return err
	}
	err := s.projectDisplayOne(ctx, tx, key)
	if err != nil {
		if _, rollback := tx.ExecContext(ctx, `ROLLBACK TO display_projection`); rollback != nil {
			return errors.Join(err, rollback)
		}
		if _, release := tx.ExecContext(ctx, `RELEASE display_projection`); release != nil {
			return errors.Join(err, release)
		}
		_, err = tx.ExecContext(ctx, `UPDATE display_state SET error='Display reconstruction failed. Raw history and export remain available.',pending=0 WHERE chat_id=?`, key.ChatID)
		return err
	}
	if key.Seq == through+1 {
		through = key.Seq
	}
	_, err = tx.ExecContext(ctx, `UPDATE display_state SET through_seq=?,pending=EXISTS(SELECT 1 FROM messages WHERE chat_id=? AND seq>? AND seq<=?),priority=0 WHERE chat_id=?`, through, key.ChatID, through, demand.Through, key.ChatID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `RELEASE display_projection`)
	return err
}

func (s *Store) projectDisplayOne(ctx context.Context, tx *sql.Tx, key MessageKey) error {
	m := Message{MessageKey: key}
	var preview []byte
	err := tx.QueryRowContext(ctx, `SELECT session_id,role,kind,time,metadata,complete,text_bytes,COALESCE((SELECT substr(bytes,1,8192) FROM message_text WHERE chat_id=? AND seq=? AND kind='text' AND chunk_no=0),X'') FROM messages WHERE chat_id=? AND seq=?`, key.ChatID, key.Seq, key.ChatID, key.Seq).Scan(&m.SessionID, &m.Role, &m.Kind, &m.Time, &m.Metadata, &m.Complete, &m.TextBytes, &preview)
	if err != nil {
		return err
	}
	var meta displayMetadata
	if err = json.Unmarshal(m.Metadata, &meta); err != nil {
		return err
	}
	v := displayVersion{Source: key.Seq, Session: m.SessionID, Role: m.Role, Kind: m.Kind, Time: m.Time, Metadata: m.Metadata, Base: key.Seq}
	snapshot := meta.Operation == "snapshot-correction"
	if m.Role == "tool" {
		v.ToolID = meta.ToolID
		if v.ToolID == "" && m.Complete {
			if v.ToolID, err = displayTyped(ctx, tx, key, "tool_id"); err != nil {
				return err
			}
		}
		v.Title, v.Status = meta.ToolTitle, meta.ToolStatus
		if meta.HeaderBytes != nil && *meta.HeaderBytes >= 0 {
			v.BodyOffset = min(*meta.HeaderBytes, m.TextBytes)
		} else {
			header, _, found := strings.Cut(string(preview), "\n\n")
			if found {
				v.BodyOffset = int64(len(header) + 2)
			} else if m.TextBytes <= int64(len(preview)) {
				v.BodyOffset = m.TextBytes
			} else {
				v.ToolID = ""
			}
			title, rest, line := strings.Cut(header, "\n")
			if v.Title == "" {
				v.Title = title
			}
			if v.Status == "" && line && strings.HasPrefix(rest, "Status: ") {
				v.Status, _, _ = strings.Cut(strings.TrimPrefix(rest, "Status: "), "\n")
			}
		}
		if len(v.Title) > MetadataBytes {
			v.Title = ""
		}
		if len(v.Status) > 128 {
			v.Status = ""
		}
		input, e := displayTyped(ctx, tx, key, "tool_input")
		if e != nil {
			return e
		}
		var in struct {
			Command string `json:"command"`
		}
		if json.Unmarshal([]byte(input), &in) == nil && len(in.Command) <= MetadataBytes {
			v.Command = in.Command
		}
		if meta.ToolMode != "" {
			snapshot = meta.ToolMode == "snapshot"
		} else {
			var provider string
			if err = tx.QueryRowContext(ctx, `SELECT provider FROM provider_sessions WHERE id=?`, m.SessionID).Scan(&provider); err != nil {
				return err
			}
			snapshot = providers.For(provider).SnapshotToolCalls && (meta.UpdateKind == "tool_call" || v.Status == "completed" || v.Status == "failed")
		}
	}
	identity := displayIdentity(m, meta, v.ToolID)
	if err = tx.QueryRowContext(ctx, `SELECT item_seq FROM display_items WHERE chat_id=? AND identity=?`, key.ChatID, identity).Scan(&v.Item); errors.Is(err, sql.ErrNoRows) {
		v.Item = key.Seq
		_, err = tx.ExecContext(ctx, `INSERT INTO display_items(chat_id,item_seq,identity) VALUES(?,?,?) ON CONFLICT(chat_id,item_seq) DO UPDATE SET identity=excluded.identity`, key.ChatID, v.Item, identity)
	}
	if err != nil {
		return err
	}
	previous, e := scanDisplayVersion(tx.QueryRowContext(ctx, `SELECT `+displayVersionColumns+` FROM display_versions WHERE chat_id=? AND item_seq=? AND source_seq<? ORDER BY source_seq DESC LIMIT 1`, key.ChatID, v.Item, key.Seq))
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	hasPrevious := e == nil
	if hasPrevious {
		v.Base = previous.Base
		v.Bytes = previous.Bytes
		if v.Title == "" {
			v.Title = previous.Title
		}
		if v.Status == "" {
			v.Status = previous.Status
		}
		if v.Command == "" {
			v.Command = previous.Command
		}
	}
	if hasPrevious && previous.Terminal && !snapshot {
		v.Base, v.Bytes, v.Title, v.Status, v.Command, v.Terminal = previous.Base, previous.Bytes, previous.Title, previous.Status, previous.Command, true
	} else {
		if snapshot {
			v.Base = key.Seq
			v.Bytes = 0
		}
		body := max(int64(0), m.TextBytes-v.BodyOffset)
		v.Start = v.Bytes
		v.Separator = m.Role == "tool" && body > 0 && v.Bytes > 0
		if v.Separator {
			v.Bytes++
		}
		v.Bytes += body
		v.End = v.Bytes
		v.Include = body > 0
		v.Terminal = snapshot && (m.Role != "tool" || v.Status == "completed" || v.Status == "failed")
	}
	// A previously unattributed active row can acquire its explicit tool ID
	// when that typed field commits. Only derived rows move; raw keys do not.
	var oldItem int64
	e = tx.QueryRowContext(ctx, `SELECT item_seq FROM display_versions WHERE chat_id=? AND source_seq=?`, key.ChatID, key.Seq).Scan(&oldItem)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO display_versions(chat_id,`+displayVersionColumns+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, key.ChatID, v.Source, v.Item, v.Session, v.Role, v.Kind, v.Time, v.Metadata, v.Base, v.Bytes, v.BodyOffset, v.Start, v.End, v.Separator, v.Include, v.Terminal, v.Title, v.Status, v.Command, v.ToolID)
	if err != nil {
		return err
	}
	if oldItem != 0 && oldItem != v.Item {
		_, err = tx.ExecContext(ctx, `DELETE FROM display_items WHERE chat_id=? AND item_seq=? AND NOT EXISTS(SELECT 1 FROM display_versions WHERE chat_id=? AND item_seq=?)`, key.ChatID, oldItem, key.ChatID, oldItem)
	}
	return err
}
