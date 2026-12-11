// Package bus is Dinah's message bus: sessions, workspaces, messages,
// rooms, releases and verdicts, kept in one SQLite file that every dinah
// process opens.
package bus

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"studio/internal/fileaccess"
	"studio/internal/places"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"studio/internal/profile"
)

// Bus is an open connection to the bus's database.
type Bus struct {
	accessMu       sync.Mutex
	access         *fileaccess.Service
	accessDefaults func() ([]fileaccess.Rule, error)
	db             *sql.DB
	now            func() time.Time
	// dir is the folder the database is in.
	dir string
}

const schema = `
CREATE TABLE IF NOT EXISTS message_presentation (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
 shown_text TEXT NOT NULL,
 references_json TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS request_settlements (
 request_id TEXT PRIMARY KEY,
 status TEXT NOT NULL,
 settled_at TEXT NOT NULL,
 actor_kind TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS request_settlement_operations (
 actor TEXT NOT NULL,
 command TEXT NOT NULL,
 operation_id TEXT NOT NULL,
 fingerprint TEXT NOT NULL,
 receipt TEXT NOT NULL,
 PRIMARY KEY(actor,command,operation_id)
);
CREATE TABLE IF NOT EXISTS request_completion_obligations (
 request_id TEXT PRIMARY KEY,
 recipient TEXT NOT NULL,
 outcome TEXT NOT NULL,
 wording TEXT NOT NULL,
 message_id INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS decision_answer_origins (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id),
 origin TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS person_requests (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id),
 asker TEXT NOT NULL,
 operation_id TEXT NOT NULL,
 fingerprint TEXT NOT NULL,
 revision INTEGER NOT NULL,
 closed INTEGER NOT NULL,
 questions TEXT NOT NULL,
 UNIQUE (asker, operation_id)
);
CREATE TABLE IF NOT EXISTS mention_acknowledgements (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id),
 opened_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS decision_operations (
 operation_id TEXT PRIMARY KEY,
 fingerprint TEXT NOT NULL,
 receipt TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS decision_previews (
 token TEXT PRIMARY KEY,
 preview TEXT NOT NULL,
 expires_at INTEGER NOT NULL,
 consumed INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS workspaces (
	key  TEXT PRIMARY KEY,
	path TEXT NOT NULL,
	name TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
	id             TEXT PRIMARY KEY,
	name           TEXT NOT NULL,
	workspace      TEXT NOT NULL,
	title          TEXT NOT NULL DEFAULT '',
	started_at     TEXT NOT NULL,
	last_seen      TEXT NOT NULL,
	ended_at       TEXT,
	stop_continues INTEGER NOT NULL DEFAULT 0,
	hops           INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS messages (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	created_at     TEXT NOT NULL,
	kind           TEXT NOT NULL,
	from_session   TEXT NOT NULL DEFAULT '',
	from_name      TEXT NOT NULL,
	from_workspace TEXT NOT NULL DEFAULT '',
	to_label       TEXT NOT NULL,
	room           TEXT NOT NULL DEFAULT '',
	reply_to       INTEGER NOT NULL DEFAULT 0,
	text           TEXT NOT NULL,
	version        TEXT NOT NULL DEFAULT '',
	verdict        TEXT NOT NULL DEFAULT '',
	hops           INTEGER NOT NULL DEFAULT 0,
	mentions       TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS attachments (
	message_id INTEGER NOT NULL,
	idx        INTEGER NOT NULL,
	path       TEXT NOT NULL,
	rel        TEXT NOT NULL,
	sha256     TEXT NOT NULL,
	size       INTEGER NOT NULL,
	mime       TEXT NOT NULL DEFAULT '',
	stored     INTEGER NOT NULL DEFAULT 0,
	removed_at TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (message_id, idx)
);
CREATE TABLE IF NOT EXISTS host_results (
	key        TEXT PRIMARY KEY,
	recipient  TEXT NOT NULL,
	message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS deliveries (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	message_id        INTEGER NOT NULL,
	recipient_kind    TEXT NOT NULL,
	recipient         TEXT NOT NULL,
	delivered_session TEXT NOT NULL DEFAULT '',
	delivered_at      TEXT
);
CREATE INDEX IF NOT EXISTS deliveries_waiting ON deliveries (recipient_kind, recipient, delivered_at);
CREATE TABLE IF NOT EXISTS rooms (
	name       TEXT PRIMARY KEY,
	created_at TEXT NOT NULL,
	title      TEXT NOT NULL DEFAULT '',
	turn_budget INTEGER NOT NULL DEFAULT -1,
	turns_used  INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS room_renames (
	room       TEXT NOT NULL,
	old_title  TEXT NOT NULL,
	renamed_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS team_members (
	member  TEXT PRIMARY KEY,
	lead    TEXT NOT NULL,
	since   TEXT NOT NULL,
	retired INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS team_members_lead ON team_members (lead);
CREATE TABLE IF NOT EXISTS team_budgets (
	lead      TEXT NOT NULL,
	provider  TEXT NOT NULL,
	unit      TEXT NOT NULL,
	allowance INTEGER NOT NULL,
	PRIMARY KEY (lead, provider)
);
CREATE TABLE IF NOT EXISTS team_usage (
	session  TEXT NOT NULL,
	provider TEXT NOT NULL,
	unit     TEXT NOT NULL,
	at       INTEGER NOT NULL,
	amount   INTEGER NOT NULL,
	known    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS team_usage_session ON team_usage (session, at);
CREATE TABLE IF NOT EXISTS relays (
	message_id INTEGER PRIMARY KEY,
	member     TEXT NOT NULL,
	lead       TEXT NOT NULL,
	created_at TEXT NOT NULL,
	state      TEXT NOT NULL DEFAULT 'pending',
	reason     TEXT NOT NULL DEFAULT '',
	reported   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS room_members (
	room        TEXT NOT NULL,
	member_kind TEXT NOT NULL,
	member      TEXT NOT NULL,
	PRIMARY KEY (room, member_kind, member)
);
CREATE TABLE IF NOT EXISTS subscriptions (
	consumer TEXT NOT NULL,
	library  TEXT NOT NULL,
	PRIMARY KEY (consumer, library)
);
CREATE TABLE IF NOT EXISTS steers (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	session      TEXT NOT NULL,
	text         TEXT NOT NULL,
	created_at   TEXT NOT NULL,
	delivered_at TEXT,
	withdrawn_at TEXT
);
CREATE INDEX IF NOT EXISTS steers_waiting ON steers (session, delivered_at, withdrawn_at);
CREATE TABLE IF NOT EXISTS agent_sessions (
	agent_session TEXT PRIMARY KEY,
	session       TEXT NOT NULL,
	bound_at      TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS hook_turns (
 session TEXT PRIMARY KEY,
 token TEXT NOT NULL,
 active INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS steering_submissions (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 session TEXT NOT NULL,
 payload TEXT NOT NULL,
 state TEXT NOT NULL,
 created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS web_codes (
	code       TEXT PRIMARY KEY,
	expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS web_sessions (
	token      TEXT PRIMARY KEY,
	token_version INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	last_used_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS web_session_policy (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	idle_days INTEGER NOT NULL CHECK (idle_days BETWEEN 1 AND 3650),
	absolute_days INTEGER NOT NULL CHECK (absolute_days BETWEEN 1 AND 3650)
);
INSERT OR IGNORE INTO web_session_policy (id, idle_days, absolute_days) VALUES (1, 30, 90);
CREATE TABLE IF NOT EXISTS group_attention_policy (
 id INTEGER PRIMARY KEY CHECK (id = 1),
 member_limit INTEGER NOT NULL CHECK (member_limit BETWEEN 1 AND 10),
 minutes INTEGER NOT NULL CHECK (minutes BETWEEN 1 AND 1440)
);
INSERT OR IGNORE INTO group_attention_policy (id, member_limit, minutes) VALUES (1, 3, 30);
CREATE INDEX IF NOT EXISTS messages_group_history ON messages(room, id);
CREATE INDEX IF NOT EXISTS messages_decision_replies ON messages(reply_to, from_session, from_name, kind);
CREATE INDEX IF NOT EXISTS messages_group_attention_time ON messages(room, julianday(created_at));
CREATE INDEX IF NOT EXISTS messages_group_kind_history ON messages(room, kind, id);
CREATE TABLE IF NOT EXISTS changes (
	id      INTEGER PRIMARY KEY CHECK (id = 1),
	counter INTEGER NOT NULL
);
INSERT OR IGNORE INTO changes (id, counter) VALUES (1, 0);
CREATE TABLE IF NOT EXISTS person (
	id   INTEGER PRIMARY KEY CHECK (id = 1),
	name TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS decision_start (
 id INTEGER PRIMARY KEY CHECK (id=1),
 started_at TEXT NOT NULL,
 after_message INTEGER NOT NULL
);
INSERT OR IGNORE INTO decision_start
 SELECT 1, strftime('%Y-%m-%dT%H:%M:%fZ','now'), COALESCE(MAX(id),0) FROM messages;
CREATE INDEX IF NOT EXISTS deliveries_decision_message ON deliveries(message_id,recipient_kind);
CREATE INDEX IF NOT EXISTS messages_person_group ON messages(room,id) WHERE from_session='' AND from_name='paul';
CREATE INDEX IF NOT EXISTS person_requests_open ON person_requests(closed,message_id);
CREATE TABLE IF NOT EXISTS message_origins (
	message_id INTEGER PRIMARY KEY,
	exporter   TEXT NOT NULL,
	origin     INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS message_origins_source ON message_origins (exporter, origin);
`

// HostedVar is set in the environment of the agents Dinah's window runs.
// Those agents load the person's own Claude Code settings, so they start
// `dinah mcp` and run `dinah hook` as any session does; the window puts its
// chats on the bus itself, and those copies stand down when they see this
// variable. Claude Code documents that a hook process inherits the parent
// environment (https://code.claude.com/docs/en/hooks). The profile gives
// its name, DINAH_HOSTED for Dinah.
var HostedVar = profile.Current().HostedVar()

// Hosted reports whether this process was started by an agent that runs in
// the window of a product built from this source, this product's or another
// (profile.HostedVars).
func Hosted() bool {
	for _, name := range profile.Current().HostedVars() {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}

// Home returns the folder where Dinah keeps its state: the profile's home
// variable (DINAH_HOME) when it is set, otherwise the profile's home folder
// (.dinah) in the person's home folder.
func Home() (string, error) { return places.StateHome(profile.Current()) }

// Open opens the bus database in Home, creating it when it is missing.
func Open() (*Bus, error) {
	home, err := Home()
	if err != nil {
		return nil, err
	}
	return OpenAt(filepath.Join(home, "bus.db"))
}

const busSchemaVersion = 1

// OpenAt opens the bus database at path.
func OpenAt(path string) (*Bus, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		db.Close()
		return nil, err
	}
	if version < 0 || version > busSchemaVersion {
		db.Close()
		return nil, fmt.Errorf("unsupported bus schema version %d", version)
	}
	if version == busSchemaVersion {
		// Older writers must never restore plaintext web credentials, even
		// when the schema itself needs no preparation.
		if _, err := db.Exec(`DELETE FROM web_sessions WHERE token_version != 1`); err != nil {
			db.Close()
			return nil, err
		}
		// Add team_instructions in place while keeping busSchemaVersion at 1 so
		// an installed binary upgrading bus.db does not lock out an already-running
		// window's helpers.
		var hasTeamInstructions int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'team_instructions'`).Scan(&hasTeamInstructions); err != nil {
			db.Close()
			return nil, err
		}
		if hasTeamInstructions == 0 {
			if _, err := db.Exec(teamInstructionsSchema); err != nil {
				db.Close()
				return nil, err
			}
		}
		return &Bus{db: db, now: time.Now, dir: filepath.Dir(path)}, nil
	}
	if err := prepareBusSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("prepare the bus database: %w", err)
	}
	if err := upgrade(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("upgrade the bus database: %w", err)
	}
	if err := publishBusSchemaVersion(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Bus{db: db, now: time.Now, dir: filepath.Dir(path)}, nil
}

func publishBusSchemaVersion(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > busSchemaVersion {
		return fmt.Errorf("unsupported bus schema version %d", version)
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version=%d`, busSchemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func prepareBusSchema(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema + subagentSchema + teamInstructionsSchema); err != nil {
		return err
	}
	return tx.Commit()
}

// columns added since the first release, which CREATE TABLE IF NOT EXISTS
// does not add to a database made before them.
var added = []struct{ table, column, decl string }{
	{"messages", "attention_reason", "TEXT NOT NULL DEFAULT ''"},
	{"messages", "attention_reach", "TEXT NOT NULL DEFAULT ''"},
	{"web_sessions", "token_version", "INTEGER NOT NULL DEFAULT 0"},
	{"web_sessions", "last_used_at", "TEXT NOT NULL DEFAULT ''"},
	{"deliveries", "inbox_dismissed_at", "TEXT"},
	{"sessions", "removed_at", "TEXT"},
	{"deliveries", "cancelled_at", "TEXT"},
	{"deliveries", "cancel_reason", "TEXT NOT NULL DEFAULT ''"},
	{"steers", "turn_token", "TEXT NOT NULL DEFAULT ''"},
	{"agent_sessions", "turn_token", "TEXT NOT NULL DEFAULT ''"},
	{"agent_sessions", "prompt_id", "TEXT NOT NULL DEFAULT ''"},
	{"sessions", "hops", "INTEGER NOT NULL DEFAULT 0"},
	{"messages", "hops", "INTEGER NOT NULL DEFAULT 0"},
	{"messages", "mentions", "TEXT NOT NULL DEFAULT ''"},
	// A workspace's label is its name in the window (titles.go), and a
	// message's to_kind and to_key say whom it was addressed to, so its
	// heading can show the recipient's current title.
	{"workspaces", "label", "TEXT NOT NULL DEFAULT ''"},
	{"messages", "to_kind", "TEXT NOT NULL DEFAULT ''"},
	{"messages", "to_key", "TEXT NOT NULL DEFAULT ''"},
	// A group chat's name as people and agents read it; the row's name is
	// its key (rooms.go).
	{"rooms", "title", "TEXT NOT NULL DEFAULT ''"},
	// A group's turn budget and the turns used since the person last posted
	// in it (rooms.go); -1 is no budget, which every group starts with.
	{"rooms", "turn_budget", "INTEGER NOT NULL DEFAULT -1"},
	{"rooms", "turns_used", "INTEGER NOT NULL DEFAULT 0"},
	// The person's attached files are copies the bus keeps in its own
	// folder (attachments.go): stored marks them, mime is the type the
	// window gave, and removed_at is when the person removed the copy.
	// A team's channel is marked with its lead's session, and a message a team member
	// addressed to the person carries the lead it was rerouted to (teams.go).
	{"rooms", "lead", "TEXT NOT NULL DEFAULT ''"},
	{"messages", "relay_lead", "TEXT NOT NULL DEFAULT ''"},
	// When a chat's hook turn began and ended, kept so that a steer that could not be offered can be explained (steers.go).
	{"hook_turns", "began_at", "TEXT NOT NULL DEFAULT ''"},
	{"hook_turns", "ended_at", "TEXT NOT NULL DEFAULT ''"},
	{"attachments", "mime", "TEXT NOT NULL DEFAULT ''"},
	{"attachments", "stored", "INTEGER NOT NULL DEFAULT 0"},
	{"attachments", "removed_at", "TEXT NOT NULL DEFAULT ''"},
	// A team member's remit is the brief it was started with, kept apart from its current task (teams.go,
	// docs/design/team-duplication.md); a member started before it was kept has none here.
	{"team_members", "remit", "TEXT NOT NULL DEFAULT ''"},
}

func upgrade(db *sql.DB) error {
	for _, a := range added {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, a.table, a.column).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, a.table, a.column, a.decl)); err != nil {
			// Another dinah process may have added it first.
			if strings.Contains(err.Error(), "duplicate column") {
				continue
			}
			return err
		}
		if a.table == "messages" && a.column == "to_key" {
			if err := addressOldMessages(db); err != nil {
				return err
			}
		}
	}
	if err := upgradeStatusQueries(db); err != nil {
		return err
	}
	if err := migrateRoleRemits(db); err != nil {
		return err
	}
	// Version zero rows contain bearer tokens. Invalidate them instead of
	// converting copied plaintext credentials into valid hashes.
	if _, err := db.Exec(`DELETE FROM web_sessions WHERE token_version != 1`); err != nil {
		return err
	}
	// Trusted workspace links were removed. Existing link records are discarded.
	if _, err := db.Exec(`DROP TABLE IF EXISTS links`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TRIGGER IF NOT EXISTS reject_removed_recipient BEFORE INSERT ON deliveries
 WHEN NEW.recipient_kind='session' AND EXISTS (SELECT 1 FROM sessions WHERE id=NEW.recipient AND removed_at IS NOT NULL)
 BEGIN SELECT RAISE(ABORT, 'the recipient chat was removed'); END;`); err != nil {
		return err
	}
	// A restored queue waits for an explicit open or a newly committed delivery.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS recipient_recycle (recipient TEXT PRIMARY KEY, restored INTEGER NOT NULL DEFAULT 0);
 CREATE TRIGGER IF NOT EXISTS wake_restored_recipient AFTER INSERT ON deliveries
 WHEN NEW.recipient_kind='session'
 BEGIN DELETE FROM recipient_recycle WHERE recipient=NEW.recipient AND restored=1; END;`); err != nil {
		return err
	}
	if err := convertRooms(db); err != nil {
		return err
	}
	// These indexes use columns added above, so they follow the column
	// migration when an older database is opened. No stored row is changed.
	_, err := db.Exec(`
 CREATE INDEX IF NOT EXISTS deliveries_pending ON deliveries(recipient_kind,recipient,message_id)
 WHERE delivered_at IS NULL AND cancelled_at IS NULL;
 CREATE INDEX IF NOT EXISTS deliveries_human_cursor ON deliveries(recipient_kind,message_id)
 WHERE recipient_kind='human' AND cancelled_at IS NULL;
 CREATE INDEX IF NOT EXISTS deliveries_human_unread ON deliveries(recipient_kind,delivered_at,message_id)
 WHERE recipient_kind='human' AND delivered_at IS NULL AND cancelled_at IS NULL;
 CREATE INDEX IF NOT EXISTS deliveries_human_decisions ON deliveries(recipient_kind,message_id)
 WHERE recipient_kind='human' AND cancelled_at IS NULL AND inbox_dismissed_at IS NULL;
 `)
	if err != nil {
		return err
	}
	return upgradeViewChanges(db)
}

// addressOldMessages records whom each message sent before to_kind existed
// was addressed to, where its record shows it, so its heading shows the
// recipient's current title rather than the name it was sent to. A message
// to a workspace has that workspace's name as its label; one to a chat was
// delivered to that chat alone. Any other message keeps its label. The
// process that adds the column does this once, in one transaction.
func addressOldMessages(db *sql.DB) error {
	t, err := db.Begin()
	if err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE messages SET to_kind = 'human' WHERE to_kind = '' AND room = '' AND to_label = 'paul'`,
		`UPDATE messages SET to_kind = 'room', to_key = room WHERE to_kind = '' AND room <> ''`,
		`UPDATE messages SET to_kind = 'workspace', to_key = (SELECT key FROM workspaces WHERE name = messages.to_label)
			WHERE to_kind = '' AND kind <> 'release' AND to_label IN (SELECT name FROM workspaces)`,
		`UPDATE messages SET to_kind = 'session', to_key = (SELECT recipient FROM deliveries d WHERE d.message_id = messages.id)
			WHERE to_kind = '' AND kind IN ('text', 'host_result')
			AND (SELECT COUNT(*) FROM deliveries d WHERE d.message_id = messages.id) = 1
			AND (SELECT COUNT(*) FROM deliveries d WHERE d.message_id = messages.id AND d.recipient_kind = 'session') = 1`,
	} {
		if _, err := t.Exec(q); err != nil {
			t.Rollback()
			return err
		}
	}
	return t.Commit()
}

// Close closes the database.
func (b *Bus) Close() error {
	b.accessMu.Lock()
	if b.access != nil {
		b.access.ReleaseNetworkRoots()
		_ = b.access.Store.Close()
	}
	b.accessMu.Unlock()
	return b.db.Close()
}

func (b *Bus) stamp() string { return b.now().UTC().Format(time.RFC3339Nano) }

// tx runs f in an immediate transaction and records a change for the page.
func (b *Bus) tx(ctx context.Context, f func(*sql.Tx) error) error {
	return b.txChanged(ctx, func(t *sql.Tx) (bool, error) {
		return true, f(t)
	})
}

// txChanged lets a check and its conditional write share the same immediate
// transaction. Only a committed change advances the page's legacy counter.
func (b *Bus) txChanged(ctx context.Context, f func(*sql.Tx) (bool, error)) error {
	t, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	changed, err := f(t)
	if err != nil {
		t.Rollback()
		return err
	}
	if changed {
		if _, err := t.Exec(`UPDATE changes SET counter = counter + 1 WHERE id = 1`); err != nil {
			t.Rollback()
			return err
		}
	}
	return t.Commit()
}

// ChangeCounter returns a number that grows on every change to the bus.
func (b *Bus) ChangeCounter(ctx context.Context) (int64, error) {
	var n int64
	err := b.db.QueryRowContext(ctx, `SELECT counter FROM changes WHERE id = 1`).Scan(&n)
	return n, err
}

// WorkspaceKey returns the key under which a workspace folder is stored.
// Windows and macOS compare paths without regard to case.
func WorkspaceKey(path string) string {
	p := filepath.Clean(path)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}

// ErrNotFound is returned when a session, workspace, room or message does
// not exist.
var ErrNotFound = errors.New("not found")
