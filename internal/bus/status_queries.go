package bus

import (
	"database/sql"
	"fmt"
	"strings"
)

// upgradeStatusQueries runs once under the database's immediate writer lock.
// Triggers cover inserts by an older running desktop as well as current sends
// and imports. Their rows commit or roll back with the source message.
func upgradeStatusQueries(db *sql.DB) error {
	t, err := db.Begin()
	if err != nil {
		return err
	}
	defer t.Rollback()
	if _, err := t.Exec(`CREATE TABLE IF NOT EXISTS bus_query_migrations (name TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	var ready int
	if err := t.QueryRow(`SELECT COUNT(*) FROM bus_query_migrations WHERE name='status-v1'`).Scan(&ready); err != nil {
		return err
	}
	if ready != 0 {
		return t.Commit()
	}
	if _, err := t.Exec(`
CREATE INDEX IF NOT EXISTS messages_room_time ON messages(room,created_at);
CREATE INDEX IF NOT EXISTS deliveries_pending_status ON deliveries(message_id,recipient_kind)
 WHERE delivered_at IS NULL AND cancelled_at IS NULL;
CREATE TABLE message_mentions (
 message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 lead TEXT NOT NULL,
 member TEXT NOT NULL COLLATE NOCASE,
 PRIMARY KEY(message_id,member)
) WITHOUT ROWID;
CREATE INDEX message_mentions_latest ON message_mentions(lead,member,message_id DESC);
`); err != nil {
		return err
	}
	// CTEs inside trigger sub-selects are documented SQLite syntax. Splitting
	// the stored delimiter format avoids JSON escaping or a process-local SQL
	// function that an older writer would not have registered.
	insert := `INSERT OR IGNORE INTO message_mentions(message_id,lead,member)
SELECT NEW.id,NEW.from_session,member FROM (
 WITH RECURSIVE tokens(rest,member) AS (
  SELECT CASE WHEN instr(NEW.mentions,',')>0 THEN substr(NEW.mentions,instr(NEW.mentions,',')+1) ELSE '' END,''
  UNION ALL SELECT substr(rest,instr(rest,',')+1),substr(rest,1,instr(rest,',')-1)
  FROM tokens WHERE instr(rest,',')>0
 ) SELECT member FROM tokens WHERE member<>''
) WHERE NEW.kind='text';`
	for _, statement := range []string{
		`CREATE TRIGGER message_mentions_insert AFTER INSERT ON messages BEGIN ` + insert + ` END`,
		`CREATE TRIGGER message_mentions_update AFTER UPDATE OF mentions,from_session,kind ON messages BEGIN
 DELETE FROM message_mentions WHERE message_id=OLD.id; ` + insert + ` END`,
		`CREATE TRIGGER message_mentions_delete AFTER DELETE ON messages BEGIN
 DELETE FROM message_mentions WHERE message_id=OLD.id; END`,
	} {
		if _, err := t.Exec(statement); err != nil {
			return err
		}
	}
	rows, err := t.Query(`SELECT id,from_session,mentions FROM messages WHERE kind='text' AND mentions<>''`)
	if err != nil {
		return err
	}
	add, err := t.Prepare(`INSERT OR IGNORE INTO message_mentions(message_id,lead,member) VALUES (?,?,?)`)
	if err != nil {
		rows.Close()
		return err
	}
	for rows.Next() {
		var id int64
		var lead, raw string
		if err := rows.Scan(&id, &lead, &raw); err != nil {
			rows.Close()
			add.Close()
			return err
		}
		if first := strings.IndexByte(raw, ','); first >= 0 {
			parts := strings.Split(raw[first+1:], ",")
			for _, member := range parts[:len(parts)-1] {
				if member != "" {
					if _, err := add.Exec(id, lead, member); err != nil {
						rows.Close()
						add.Close()
						return err
					}
				}
			}
		}
	}
	err = rows.Err()
	rows.Close()
	add.Close()
	if err != nil {
		return err
	}
	if err := installPendingStatus(t); err != nil {
		return err
	}
	if _, err := t.Exec(`INSERT INTO bus_query_migrations(name) VALUES ('status-v1')`); err != nil {
		return err
	}
	if err := t.Commit(); err != nil {
		return fmt.Errorf("commit status query migration: %w", err)
	}
	return nil
}
