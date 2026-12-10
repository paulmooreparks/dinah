package bus

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"
)

// migrateRoleRemits copies explicit metadata without consulting conversation data.
func migrateRoleRemits(db *sql.DB) error {
	t, err := db.Begin()
	if err != nil {
		return err
	}
	defer t.Rollback()
	for _, query := range []string{
		`CREATE TABLE IF NOT EXISTS team_role_remits (session TEXT PRIMARY KEY, remit TEXT NOT NULL)`,
		`INSERT OR IGNORE INTO team_role_remits(session,remit) SELECT tm.member,tm.remit FROM team_members tm JOIN sessions s ON s.id=tm.member WHERE trim(tm.remit)<>''`,
		`CREATE TRIGGER IF NOT EXISTS keep_inserted_role_remit AFTER INSERT ON team_members WHEN trim(NEW.remit)<>'' BEGIN INSERT INTO team_role_remits(session,remit) VALUES(NEW.member,NEW.remit) ON CONFLICT(session) DO UPDATE SET remit=excluded.remit; END`,
		`CREATE TRIGGER IF NOT EXISTS keep_updated_role_remit AFTER UPDATE OF remit ON team_members WHEN trim(NEW.remit)<>'' BEGIN INSERT INTO team_role_remits(session,remit) VALUES(NEW.member,NEW.remit) ON CONFLICT(session) DO UPDATE SET remit=excluded.remit; END`,
		`CREATE TRIGGER IF NOT EXISTS delete_removed_role_remit AFTER DELETE ON sessions BEGIN DELETE FROM team_role_remits WHERE session=OLD.id; END`,
	} {
		if _, err = t.Exec(query); err != nil {
			return err
		}
	}
	return t.Commit()
}

// SetRoleRemit authorizes the trusted caller and stores explicit text in one transaction.
func (b *Bus) SetRoleRemit(ctx context.Context, caller, target, remit string) error {
	if !utf8.ValidString(remit) || strings.TrimSpace(remit) == "" || utf8.RuneCountInString(remit) > 32768 {
		return errors.New("remit must contain text and at most 32768 Unicode characters")
	}
	return b.tx(ctx, func(t *sql.Tx) error {
		for _, id := range []string{caller, target} {
			var exists int
			if err := t.QueryRow(`SELECT count(*) FROM sessions WHERE id=? AND removed_at IS NULL`, id).Scan(&exists); err != nil {
				return err
			}
			if exists != 1 {
				return ErrNotFound
			}
		}
		{
			allowed := caller == target
			seen := map[string]bool{target: true}
			cur := target
			for {
				var parent string
				err := t.QueryRow(`SELECT tm.lead FROM team_members tm JOIN sessions s ON s.id=tm.lead AND s.removed_at IS NULL WHERE tm.member=?`, cur).Scan(&parent)
				if errors.Is(err, sql.ErrNoRows) {
					if allowed {
						break
					}
					return errors.New("role is outside the calling chat's tree")
				}
				if err != nil {
					return err
				}
				if seen[parent] {
					return errors.New("role tree contains a cycle")
				}
				if parent == caller {
					allowed = true
				}
				seen[parent] = true
				cur = parent
			}
		}
		if _, err := t.Exec(`INSERT INTO team_role_remits(session,remit) VALUES(?,?) ON CONFLICT(session) DO UPDATE SET remit=excluded.remit`, target, remit); err != nil {
			return err
		}
		_, err := t.Exec(`UPDATE team_members SET remit=? WHERE member=?`, remit, target)
		return err
	})
}

// ClearRoleRemit removes explicit role instructions for session in one transaction.
func (b *Bus) ClearRoleRemit(ctx context.Context, session string) error {
	if session == "" {
		return errors.New("a role's instructions need its chat")
	}
	return b.tx(ctx, func(t *sql.Tx) error {
		if _, err := t.Exec(`DELETE FROM team_role_remits WHERE session = ?`, session); err != nil {
			return err
		}
		_, err := t.Exec(`UPDATE team_members SET remit = '' WHERE member = ?`, session)
		return err
	})
}
