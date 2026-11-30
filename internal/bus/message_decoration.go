package bus

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
)

const messageDecorationChunk = 64

type messageDecorationReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}
type decorationIdentity struct {
	title, name, label string
	workspace          bool
}

func decorationChunks[T any](values []T, visit func([]T) error) error {
	for len(values) > 0 {
		n := min(len(values), messageDecorationChunk)
		if err := visit(values[:n]); err != nil {
			return err
		}
		values = values[n:]
	}
	return nil
}
func decorationParameters[T any](values []T) (string, []any) {
	args := make([]any, len(values))
	for i, v := range values {
		args[i] = v
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(values)), ","), args
}
func decorationRows(ctx context.Context, q messageDecorationReader, query string, args []any, read func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// decorateMessages reads only the chosen message IDs. Fixed parameter chunks
// bound query work without one statement per row or per repeated mention.
func decorateMessages(ctx context.Context, q messageDecorationReader, ms []Message) error {
	if len(ms) == 0 {
		return nil
	}
	positions := make(map[int64]int, len(ms))
	duplicates := map[int64][]int{}
	var ids []int64
	identitySet := map[string]bool{}
	for i, m := range ms {
		if _, ok := positions[m.ID]; !ok {
			ids = append(ids, m.ID)
			positions[m.ID] = i
		} else {
			duplicates[m.ID] = append(duplicates[m.ID], i)
		}
		if m.RelayLead != "" {
			identitySet[m.RelayLead] = true
		}
		for _, key := range strings.Split(m.mentions, ",") {
			if key != "" && key != WakesAll && key != Human && key != Everyone {
				identitySet[key] = true
			}
		}
	}
	if err := decorationChunks(ids, func(chunk []int64) error {
		marks, args := decorationParameters(chunk)
		if err := decorationRows(ctx, q, `SELECT message_id,shown_text,references_json FROM message_presentation WHERE message_id IN (`+marks+`)`, args, func(rows *sql.Rows) error {
			var id int64
			var shown, encoded string
			if err := rows.Scan(&id, &shown, &encoded); err != nil {
				return err
			}
			var refs []MessageReference
			if err := json.Unmarshal([]byte(encoded), &refs); err != nil {
				return err
			}
			ms[positions[id]].ShownText = &shown
			ms[positions[id]].References = refs
			for _, i := range duplicates[id] {
				ms[i].ShownText = &shown
				ms[i].References = refs
			}
			return nil
		}); err != nil {
			return err
		}
		return decorationRows(ctx, q, `SELECT message_id,idx,path,rel,sha256,size,mime,stored,removed_at <> '' FROM attachments WHERE message_id IN (`+marks+`) ORDER BY message_id,idx`, args, func(rows *sql.Rows) error {
			var id int64
			var a Attachment
			if err := rows.Scan(&id, &a.Index, &a.Path, &a.Rel, &a.SHA256, &a.Size, &a.Mime, &a.Stored, &a.Removed); err != nil {
				return err
			}
			ms[positions[id]].Attachments = append(ms[positions[id]].Attachments, a)
			for _, i := range duplicates[id] {
				ms[i].Attachments = append(ms[i].Attachments, a)
			}
			return nil
		})
	}); err != nil {
		return err
	}
	identities := map[string]decorationIdentity{}
	keys := make([]string, 0, len(identitySet))
	for key := range identitySet {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if err := decorationChunks(keys, func(chunk []string) error {
		marks, args := decorationParameters(chunk)
		return decorationRows(ctx, q, `SELECT s.id,s.title,COALESCE(w.name,''),COALESCE(w.label,''),w.key IS NOT NULL FROM sessions s LEFT JOIN workspaces w ON w.key=s.workspace WHERE s.id IN (`+marks+`)`, args, func(rows *sql.Rows) error {
			var key string
			var v decorationIdentity
			if err := rows.Scan(&key, &v.title, &v.name, &v.label, &v.workspace); err != nil {
				return err
			}
			identities[key] = v
			return nil
		})
	}); err != nil {
		return err
	}
	var fallback []string
	for _, key := range keys {
		if !identities[key].workspace {
			fallback = append(fallback, key)
		}
	}
	spaces := map[string]decorationIdentity{}
	if err := decorationChunks(fallback, func(chunk []string) error {
		marks, args := decorationParameters(chunk)
		return decorationRows(ctx, q, `SELECT key,name,label FROM workspaces WHERE key IN (`+marks+`)`, args, func(rows *sql.Rows) error {
			var key string
			var v decorationIdentity
			if err := rows.Scan(&key, &v.name, &v.label); err != nil {
				return err
			}
			spaces[key] = v
			return nil
		})
	}); err != nil {
		return err
	}
	for i := range ms {
		m := &ms[i]
		if v, ok := identities[m.RelayLead]; m.RelayLead != "" && ok {
			m.RelayLeadTitle = DisplayTitle(v.title, v.label)
		}
		m.Mentioned = nil
		for _, key := range strings.Split(m.mentions, ",") {
			switch key {
			case "", WakesAll:
				continue
			case Human, Everyone:
				m.Mentioned = append(m.Mentioned, Mention{Key: key, Title: key, Address: key})
				continue
			}
			if v, ok := identities[key]; ok && v.workspace {
				label := v.label
				if label == "" {
					label = v.name
				}
				shown := DisplayTitle(v.title, label)
				m.Mentioned = append(m.Mentioned, Mention{Key: key, Title: shown, Address: shown + " (" + v.name + ")"})
			} else if v, ok := spaces[key]; ok {
				label := v.label
				if label == "" {
					label = v.name
				}
				m.Mentioned = append(m.Mentioned, Mention{Key: key, Title: label, Address: v.name})
			}
		}
	}
	return nil
}
