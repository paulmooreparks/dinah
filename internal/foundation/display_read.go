package foundation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

type DisplayItem struct {
	Message
	SourceSeq  int64  `json:"sourceSeq,string"`
	ToolID     string `json:"toolId,omitempty"`
	Title      string `json:"title,omitempty"`
	Status     string `json:"status,omitempty"`
	Command    string `json:"command,omitempty"`
	Standalone bool   `json:"standalone"`
}
type DisplayPage struct {
	Items       []DisplayItem `json:"items"`
	Before      int64         `json:"before,string"`
	Through     int64         `json:"through,string"`
	HasBefore   bool          `json:"hasBefore"`
	Complete    bool          `json:"complete"`
	Backfilling bool          `json:"backfilling"`
	Warning     string        `json:"warning,omitempty"`
}

// ReadDisplayItems reads one authorized source segment, never ancestor scope.
// The caller must authorize the destination, original chat and inclusive fence.
// A zero segment fence is empty; it is never interpreted as an unfenced read.
func (s *Store) ReadDisplayItems(ctx context.Context, chat string, fence, before int64, limit int) (out DisplayPage, err error) {
	out.Items = []DisplayItem{}
	if err := s.checkDisplayReadScope(ctx, chat, fence); err != nil {
		return out, err
	}
	if fence < 0 || before < 0 || limit < 1 || limit > 64 {
		return out, ErrInvalid
	}
	if fence == 0 {
		out.Complete = true
		return out, nil
	}
	if before == 0 {
		before = 1<<63 - 1
	}
	var failure string
	err = s.db.QueryRowContext(ctx, `SELECT through_seq,error FROM display_state WHERE chat_id=?`, chat).Scan(&out.Through, &failure)
	if errors.Is(err, sql.ErrNoRows) {
		out.HasBefore = true
		out.Backfilling = true
		out.Warning = "Display reconstruction is starting."
		s.requestDisplay(ctx, chat)
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Warning = failure
	out.Complete = failure == "" && out.Through >= fence
	out.Backfilling = failure == "" && !out.Complete
	if out.Backfilling {
		out.Warning = "Display reconstruction is in progress."
		s.requestDisplay(ctx, chat)
	}
	through := min(fence, out.Through)
	rows, err := s.db.QueryContext(ctx, `SELECT v.`+joinDisplayVersionColumns()+`,m.complete,i.identity FROM display_items i JOIN display_versions v ON v.chat_id=i.chat_id AND v.source_seq=(SELECT max(source_seq) FROM display_versions WHERE chat_id=i.chat_id AND item_seq=i.item_seq AND source_seq<=?) JOIN messages m ON m.chat_id=v.chat_id AND m.seq=v.source_seq WHERE i.chat_id=? AND i.item_seq<? AND i.item_seq<=? ORDER BY i.item_seq DESC LIMIT ?`, through, chat, before, through, limit+1)
	if err != nil {
		return out, err
	}
	versions := []displayVersion{}
	completed := []bool{}
	standalone := []bool{}
	for rows.Next() {
		var v displayVersion
		var complete bool
		var identity string
		err = rows.Scan(&v.Source, &v.Item, &v.Session, &v.Role, &v.Kind, &v.Time, &v.Metadata, &v.Base, &v.Bytes, &v.BodyOffset, &v.Start, &v.End, &v.Separator, &v.Include, &v.Terminal, &v.Title, &v.Status, &v.Command, &v.ToolID, &complete, &identity)
		if err != nil {
			rows.Close()
			return out, err
		}
		if len(versions) == limit {
			out.HasBefore = true
			break
		}
		versions = append(versions, v)
		completed = append(completed, complete)
		standalone = append(standalone, strings.HasPrefix(identity, "raw:"))
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	bytes := 128
	for i, v := range versions {
		preview, e := s.readDisplayText(ctx, MessageKey{chat, v.Item}, through, 0, 2048)
		if e != nil {
			return out, e
		}
		if int64(len(preview.Text)) > v.Bytes {
			data := []byte(preview.Text)[:v.Bytes]
			for !utf8.Valid(data) {
				data = data[:len(data)-1]
			}
			preview.Text = string(data)
		}
		m := Message{MessageKey: MessageKey{chat, v.Item}, SessionID: v.Session, Role: v.Role, Kind: v.Kind, Time: v.Time, Metadata: v.Metadata, Text: preview.Text, TextBytes: v.Bytes, Complete: completed[i]}
		item := DisplayItem{Message: m, SourceSeq: v.Source, ToolID: v.ToolID, Title: v.Title, Status: v.Status, Command: v.Command, Standalone: standalone[i]}
		encoded, e := json.Marshal(item)
		if e != nil {
			return out, e
		}
		if bytes+len(encoded)+1 > 256<<10 {
			out.HasBefore = true
			break
		}
		bytes += len(encoded) + 1
		out.Items = append(out.Items, item)
		out.Before = v.Item
	}
	if !out.Complete {
		out.HasBefore = true
	}
	slices.Reverse(out.Items)
	return out, nil
}

func joinDisplayVersionColumns() string {
	// Keep the column order shared with scanDisplayVersion while qualifying
	// the outer query's columns against the item/message joins.
	return strings.ReplaceAll(displayVersionColumns, ",", ",v.")
}

func (s *Store) requestDisplay(ctx context.Context, chat string) {
	// This queues bounded metadata work; a read never runs backfill itself.
	s.writer.Lock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err == nil {
		_, err = setDisplayDemand(ctx, tx, chat)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE display_state SET priority=1 WHERE chat_id=? AND pending=1`, chat)
		}
		if err == nil {
			err = tx.Commit()
		}
		tx.Rollback()
	}
	s.writer.Unlock()
	s.wakeDisplay()
}

func (s *Store) ReadDisplayText(ctx context.Context, key MessageKey, fence, offset int64) (TextRange, error) {
	if err := s.checkDisplayReadScope(ctx, key.ChatID, fence); err != nil {
		return TextRange{}, err
	}
	return s.readDisplayText(ctx, key, fence, offset, ChunkBytes)
}

func (s *Store) checkDisplayReadScope(ctx context.Context, chat string, fence int64) error {
	if scope, ok := ctx.Value(historyScopeKey{}).(*historyScope); ok {
		if !scope.active.Load() || scope.store != s || !scope.bounded || scope.segment != chat || scope.fence != fence {
			return ErrHandoffDenied
		}
	}
	return ctx.Err()
}

func (s *Store) readDisplayText(ctx context.Context, key MessageKey, fence, offset int64, limit int) (out TextRange, err error) {
	out.Next = offset
	if key.Seq <= 0 || fence <= 0 || offset < 0 || limit < 1 || limit > ChunkBytes {
		return out, ErrInvalid
	}
	var through int64
	if err = s.db.QueryRowContext(ctx, `SELECT through_seq FROM display_state WHERE chat_id=?`, key.ChatID).Scan(&through); err != nil {
		return out, err
	}
	fence = min(fence, through)
	v, err := scanDisplayVersion(s.db.QueryRowContext(ctx, `SELECT `+displayVersionColumns+` FROM display_versions WHERE chat_id=? AND item_seq=? AND source_seq<=? ORDER BY source_seq DESC LIMIT 1`, key.ChatID, key.Seq, fence))
	if err != nil {
		return out, err
	}
	if offset > v.Bytes {
		return out, ErrInvalid
	}
	if offset == v.Bytes {
		out.Done = true
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT source_seq,body_offset,output_start,output_end,separator FROM display_versions WHERE chat_id=? AND item_seq=? AND base_seq=? AND include_body=1 AND output_start>=COALESCE((SELECT max(output_start) FROM display_versions WHERE chat_id=? AND item_seq=? AND base_seq=? AND include_body=1 AND output_start<=?),0) AND source_seq<=? ORDER BY output_start,source_seq LIMIT 64`, key.ChatID, key.Seq, v.Base, key.ChatID, key.Seq, v.Base, offset, v.Source)
	if err != nil {
		return out, err
	}
	type part struct {
		seq, body, start, end int64
		separator             bool
	}
	parts := []part{}
	for rows.Next() {
		var p part
		if err = rows.Scan(&p.seq, &p.body, &p.start, &p.end, &p.separator); err != nil {
			rows.Close()
			return out, err
		}
		parts = append(parts, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	buffer := make([]byte, 0, limit)
	for _, p := range parts {
		if p.end <= out.Next {
			continue
		}
		if p.start > out.Next {
			return out, ErrInvalid
		}
		start := p.start
		if p.separator {
			if out.Next == start {
				buffer = append(buffer, '\n')
				out.Next++
			}
			start++
		}
		if len(buffer) == limit {
			break
		}
		rawOffset := p.body + out.Next - start
		data, e := s.displayRawSlice(ctx, MessageKey{key.ChatID, p.seq}, rawOffset, min(int64(limit-len(buffer)), p.end-out.Next))
		if e != nil {
			return out, e
		}
		buffer = append(buffer, data...)
		out.Next += int64(len(data))
		if out.Next < p.end || len(buffer) == limit {
			break
		}
	}
	out.Text = string(buffer)
	out.Done = out.Next >= v.Bytes
	if !out.Done && out.Next == offset {
		return out, ErrInvalid
	}
	return out, nil
}

// displayRawSlice is used only after the enclosing projected item/fence has
// been authorized. It does not make a deleted history-only source visible.
func (s *Store) displayRawSlice(ctx context.Context, key MessageKey, offset, size int64) ([]byte, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT start_byte,bytes FROM message_text WHERE chat_id=? AND seq=? AND kind='text' AND start_byte>=COALESCE((SELECT max(start_byte) FROM message_text WHERE chat_id=? AND seq=? AND kind='text' AND start_byte<=?),0) ORDER BY start_byte`, key.ChatID, key.Seq, key.ChatID, key.Seq, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	buffer := make([]byte, 0, size)
	for rows.Next() {
		var start int64
		var data []byte
		if err = rows.Scan(&start, &data); err != nil {
			return nil, err
		}
		skip := max(int64(0), offset-start)
		if skip > int64(len(data)) {
			return nil, ErrInvalid
		}
		data = data[skip:]
		if len(data) > 0 && !utf8.RuneStart(data[0]) {
			return nil, ErrInvalid
		}
		remaining := int(size) - len(buffer)
		truncated := len(data) > remaining
		if truncated {
			data = data[:remaining]
			for len(data) > 0 && !utf8.Valid(data) {
				data = data[:len(data)-1]
			}
		}
		buffer = append(buffer, data...)
		offset = start + skip + int64(len(data))
		if len(buffer) == int(size) || truncated {
			break
		}
		if len(data) == 0 && remaining > 0 {
			break
		}
	}
	return buffer, rows.Err()
}
