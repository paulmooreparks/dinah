package bus

import (
	"context"
	"database/sql"
	"errors"
)

// WorkspaceReceipt describes committed routing, without claiming delivery.
// Closed lists currently closed window chats that received no direct copy.
func (b *Bus) WorkspaceReceipt(ctx context.Context, id int64) (workspace bool, sent, closed []string, err error) {
	t, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, nil, err
	}
	defer t.Rollback()
	err = func(t *sql.Tx) error {
		var kind, key string
		if e := t.QueryRow(`SELECT to_kind,to_key FROM messages WHERE id=?`, id).Scan(&kind, &key); e != nil {
			if errors.Is(e, sql.ErrNoRows) {
				return ErrNotFound
			}
			return e
		}
		if kind != "workspace" {
			return nil
		}
		workspace = true
		for _, query := range []struct {
			sql  string
			args []any
			out  *[]string
		}{
			{`SELECT s.title,COALESCE(NULLIF(w.label,''),w.name) FROM deliveries d
			 JOIN sessions s ON d.recipient_kind='session' AND d.recipient=s.id
			 JOIN workspaces w ON w.key=s.workspace WHERE d.message_id=? ORDER BY lower(s.title),s.id`, []any{id}, &sent},
			{`SELECT s.title,COALESCE(NULLIF(w.label,''),w.name) FROM sessions s
			 JOIN workspaces w ON w.key=s.workspace WHERE s.workspace=? AND s.ended_at IS NOT NULL
			 AND s.removed_at IS NULL AND s.id LIKE ? AND NOT EXISTS
			 (SELECT 1 FROM deliveries d WHERE d.message_id=? AND d.recipient_kind='session' AND d.recipient=s.id)
			 ORDER BY lower(s.title),s.id`, []any{key, WindowSessionPrefix + "%", id}, &closed},
		} {
			rows, e := t.Query(query.sql, query.args...)
			if e != nil {
				return e
			}
			for rows.Next() {
				var title, label string
				if e = rows.Scan(&title, &label); e != nil {
					rows.Close()
					return e
				}
				*query.out = append(*query.out, DisplayTitle(title, label))
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
		}
		return nil
	}(t)
	return
}
