package bus

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// A team's instructions are standing text the person writes for every chat
// in the team its lead leads (docs/design/layered-instructions.md). They are
// kept by the lead's session, as a team's allowances are, and given to each
// chat in the team, and in the teams below it, when its session next starts.
const teamInstructionsSchema = `
CREATE TABLE IF NOT EXISTS team_instructions (
	lead       TEXT PRIMARY KEY,
	text       TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`

// TeamInstructionsLimit is the most characters a team's instructions hold,
// as Paul decided on 9 December 2026.
const TeamInstructionsLimit = 8000

// TeamInstructions are the instructions for the team the lead leads, or "".
func (b *Bus) TeamInstructions(ctx context.Context, lead string) (string, error) {
	var text string
	err := b.db.QueryRowContext(ctx, `SELECT text FROM team_instructions WHERE lead = ?`, lead).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return text, err
}

// SetTeamInstructions sets the instructions for the team the lead leads;
// empty text removes them.
func (b *Bus) SetTeamInstructions(ctx context.Context, lead, text string) error {
	text = strings.TrimSpace(text)
	if lead == "" {
		return errors.New("a team's instructions need its lead")
	}
	if len([]rune(text)) > TeamInstructionsLimit {
		return errors.New("a team's instructions can be at most 8,000 characters")
	}
	return b.tx(ctx, func(t *sql.Tx) error {
		if text == "" {
			_, err := t.Exec(`DELETE FROM team_instructions WHERE lead = ?`, lead)
			return err
		}
		_, err := t.Exec(`INSERT INTO team_instructions (lead, text, updated_at) VALUES (?, ?, ?)
 ON CONFLICT(lead) DO UPDATE SET text = excluded.text, updated_at = excluded.updated_at`, lead, text, b.stamp())
		return err
	})
}
