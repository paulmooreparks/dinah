package bus

import (
	"context"
	"slices"
)

// roleSaidRows is the most messages RoleSaid reads.
const roleSaidRows = 200

// RoleSaid is what a role itself said to its team after the message with the
// ID after: its text messages in the group its lead leads and in the group it
// leads, oldest first. It keeps the newest messages whose texts together fit
// maxBytes, stopping at the first that does not fit, and reads at most 200.
func (b *Bus) RoleSaid(ctx context.Context, session string, after int64, maxBytes int) ([]string, error) {
	rows, err := b.db.QueryContext(ctx, `SELECT text FROM messages WHERE from_session = ? AND kind = 'text' AND id > ?
		AND room IN (SELECT name FROM rooms WHERE lead = ? OR lead = (SELECT lead FROM team_members WHERE member = ?))
		ORDER BY id DESC LIMIT ?`, session, after, session, session, roleSaidRows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	said := []string{}
	used := 0
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		if used+len(text) > maxBytes {
			break
		}
		used += len(text)
		said = append(said, text)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(said)
	return said, nil
}
