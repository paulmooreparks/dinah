package bus

import (
	"context"
	"database/sql"
)

type SessionInventoryMetadata struct {
	Title   string
	Retired bool
}

// SessionInventory reads display title and retirement for selected identities
// without a session and team query for each inventory row.
func (b *Bus) SessionInventory(ctx context.Context, ids []string) (map[string]SessionInventoryMetadata, error) {
	out := map[string]SessionInventoryMetadata{}
	err := decorationChunks(ids, func(chunk []string) error {
		marks, args := decorationParameters(chunk)
		return decorationRows(ctx, b.db, `SELECT s.id,s.title,CASE WHEN s.removed_at IS NULL AND leader.id IS NOT NULL AND leader.removed_at IS NULL THEN COALESCE(tm.retired,0) ELSE 0 END FROM sessions s JOIN workspaces w ON w.key=s.workspace LEFT JOIN team_members tm ON tm.member=s.id LEFT JOIN sessions leader ON leader.id=tm.lead WHERE s.id IN (`+marks+`)`, args, func(rows *sql.Rows) error {
			var id string
			var v SessionInventoryMetadata
			if err := rows.Scan(&id, &v.Title, &v.Retired); err != nil {
				return err
			}
			out[id] = v
			return nil
		})
	})
	return out, err
}
