package foundation

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	display displayRuntime
	db      *sql.DB
	writer  sync.Mutex
	root    string
}

const schema = `
CREATE TABLE IF NOT EXISTS chats(id TEXT PRIMARY KEY,workspace TEXT NOT NULL,title TEXT NOT NULL,active_session TEXT NOT NULL DEFAULT '',next_seq INTEGER NOT NULL DEFAULT 1,generation INTEGER NOT NULL DEFAULT 1,deleting INTEGER NOT NULL DEFAULT 0 CHECK(deleting IN (0,1)),updated_at INTEGER NOT NULL DEFAULT 0,workspace_key TEXT NOT NULL,search_title TEXT NOT NULL,visible INTEGER NOT NULL DEFAULT 1 CHECK(visible IN (0,1)),head INTEGER NOT NULL DEFAULT 1 CHECK(head IN (0,1)),recipient TEXT NOT NULL DEFAULT '',reclaim_pending INTEGER NOT NULL DEFAULT 0 CHECK(reclaim_pending IN (0,1)));
CREATE INDEX IF NOT EXISTS chat_deleting ON chats(deleting,id);
CREATE INDEX IF NOT EXISTS chat_workspace ON chats(workspace,id);
CREATE INDEX IF NOT EXISTS directory_all ON chats(updated_at DESC,id);
CREATE INDEX IF NOT EXISTS directory_workspace ON chats(workspace_key,updated_at DESC,id);
CREATE TABLE IF NOT EXISTS provider_sessions(id TEXT PRIMARY KEY,chat_id TEXT NOT NULL REFERENCES chats(id),provider TEXT NOT NULL,native_id TEXT NOT NULL,model TEXT NOT NULL,options BLOB NOT NULL,state TEXT NOT NULL DEFAULT 'active',export_name TEXT NOT NULL DEFAULT '',export_through INTEGER NOT NULL DEFAULT 0 CHECK(export_through>=0),export_bytes INTEGER NOT NULL DEFAULT 0 CHECK(export_bytes>=0),export_sha256 TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS session_chat ON provider_sessions(chat_id,id);
CREATE TABLE IF NOT EXISTS workspace_continuations(source TEXT NOT NULL REFERENCES chats(id),destination TEXT NOT NULL PRIMARY KEY REFERENCES chats(id),through_seq INTEGER NOT NULL CHECK(through_seq>=0));
CREATE INDEX IF NOT EXISTS continuation_source ON workspace_continuations(source,destination);
CREATE TABLE IF NOT EXISTS messages(chat_id TEXT NOT NULL REFERENCES chats(id),seq INTEGER NOT NULL,session_id TEXT NOT NULL REFERENCES provider_sessions(id),event_id TEXT NOT NULL,role TEXT NOT NULL,kind TEXT NOT NULL,time TEXT NOT NULL,metadata BLOB NOT NULL,complete INTEGER NOT NULL DEFAULT 0,text_bytes INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(chat_id,seq),UNIQUE(session_id,event_id));
CREATE TABLE IF NOT EXISTS message_text(chat_id TEXT NOT NULL,seq INTEGER NOT NULL,kind TEXT NOT NULL,chunk_no INTEGER NOT NULL,start_byte INTEGER NOT NULL,bytes BLOB NOT NULL CHECK(length(bytes)<=65536),PRIMARY KEY(chat_id,seq,kind,chunk_no),FOREIGN KEY(chat_id,seq) REFERENCES messages(chat_id,seq)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS message_pictures(chat_id TEXT NOT NULL,seq INTEGER NOT NULL,picture_hash TEXT NOT NULL,media_type TEXT NOT NULL,position INTEGER NOT NULL,PRIMARY KEY(chat_id,seq,position),FOREIGN KEY(chat_id,seq) REFERENCES messages(chat_id,seq)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS picture_references ON message_pictures(picture_hash);
CREATE INDEX IF NOT EXISTS text_range ON message_text(chat_id,seq,kind,start_byte);
CREATE INDEX IF NOT EXISTS prompt_range ON messages(chat_id,role,seq);
`

// InitFresh creates the marker only in an empty explicitly selected directory.
// It is intended for the fixture setup and future approved offline seeding.
func InitFresh(ctx context.Context, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !filepath.IsAbs(root) {
		return ErrInvalid
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(root, 0700); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if len(entries) != 0 {
		return ErrProfileFormat
	}
	file, err := os.OpenFile(filepath.Join(root, MarkerName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.WriteString("{\"format\":\"dinah-foundation\",\"version\":5}\n")
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

// CheckProfile performs no writes and never initializes or converts a profile.
func CheckProfile(root string) error {
	_, err := profileVersion(root)
	return err
}

func profileVersion(root string) (int, error) {
	file, err := os.Open(filepath.Join(root, MarkerName))
	if err != nil {
		return 0, errors.Join(ErrProfileFormat, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024 {
		return 0, ErrProfileFormat
	}
	var marker struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	if err = dec.Decode(&marker); err != nil {
		return 0, ErrProfileFormat
	}
	var tail any
	if dec.Decode(&tail) != io.EOF {
		return 0, ErrProfileFormat
	}
	if marker.Format != "dinah-foundation" || marker.Version != 4 && marker.Version != 5 {
		return 0, ErrProfileFormat
	}
	return marker.Version, nil
}

func Open(ctx context.Context, root string) (*Store, error) {
	marker, err := profileVersion(root)
	if err != nil {
		return nil, err
	}
	if marker != 5 {
		return nil, ErrUpgradeRequired
	}
	// The driver applies documented connection pragmas to every pooled connection.
	db, err := sql.Open("sqlite", filepath.ToSlash(filepath.Join(root, "foundation.db"))+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(10000)&_pragma=cache_size(-4096)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	fail := func(e error) (*Store, error) { db.Close(); return nil, e }
	var version int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if version == 4 {
		return fail(ErrUpgradeRequired)
	}
	if version != 0 && version != 5 {
		return fail(ErrProfileFormat)
	}
	if oldEdges, e := historicalEdgesNeedUpgrade(ctx, db); e != nil {
		return fail(e)
	} else if oldEdges {
		return fail(ErrUpgradeRequired)
	}
	if err = applySchema5(ctx, db, version); err != nil {
		return fail(err)
	}
	for _, p := range []struct {
		query string
		want  int
	}{{"PRAGMA foreign_keys", 1}, {"PRAGMA synchronous", 2}, {"PRAGMA cache_size", -4096}} {
		var got int
		if err = db.QueryRowContext(ctx, p.query).Scan(&got); err != nil {
			return fail(err)
		}
		if got != p.want {
			return fail(fmt.Errorf("foundation setting %s = %d", p.query, got))
		}
	}
	var mode string
	if err = db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		return fail(errors.Join(err, errors.New("foundation requires WAL")))
	}
	return &Store{db: db, root: root}, nil
}
func (s *Store) Close() error { s.display.stop(); return s.db.Close() }
func (s *Store) SetTitle(ctx context.Context, id, title string) error {
	if !small(title) {
		return ErrInvalid
	}
	if err := chatAvailable(ctx, s.db, id); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, "UPDATE chats SET title=?,search_title=? WHERE id=? AND deleting=0", title, foldCatalog(title), id)
	if err != nil {
		return err
	}
	return availableMutation(ctx, s.db, id, result)
}
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func small(v string) bool { return len(v) <= 1024 }
func (s *Store) CreateChat(ctx context.Context, c Chat) (Chat, error) {
	if c.ID == "" {
		c.ID = NewID()
	}
	if !small(c.ID) || !small(c.Workspace) || !small(c.Title) {
		return c, ErrInvalid
	}
	c.Generation = 1
	c.Head = true
	at := time.Now().UTC()
	if c.UpdatedAt != "" {
		var err error
		at, err = time.Parse(time.RFC3339Nano, c.UpdatedAt)
		if err != nil {
			return c, ErrInvalid
		}
	}
	c.UpdatedAt = at.Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(ctx, "INSERT INTO chats(id,workspace,title,workspace_key,search_title,updated_at) SELECT ?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?) AND NOT EXISTS(SELECT 1 FROM imported_recipient_homes WHERE recipient=?)", c.ID, c.Workspace, c.Title, workspaceKey(c.Workspace), foldCatalog(c.Title), at.UnixMicro(), c.ID, c.ID)
	if err == nil {
		if n, e := result.RowsAffected(); e != nil {
			err = e
		} else if n == 0 {
			var tombstoned bool
			if e = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM chat_tombstones WHERE chat_id=?)", c.ID).Scan(&tombstoned); e != nil {
				err = e
			} else if tombstoned {
				err = ErrChatFinalized
			} else {
				err = ErrImportConflict
			}
		}
	}
	return c, err
}
func (s *Store) AttachSession(ctx context.Context, p ProviderSession) error {
	if p.ID == "" || p.ChatID == "" || !small(p.ID) || !small(p.Provider) || !small(p.NativeID) || !small(p.Model) || len(p.Options) > MetadataBytes {
		return ErrInvalid
	}
	if len(p.Options) == 0 {
		p.Options = json.RawMessage(`{}`)
	}
	if !json.Valid(p.Options) {
		return ErrInvalid
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = chatAvailable(ctx, tx, p.ChatID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO provider_sessions(id,chat_id,provider,native_id,model,options) VALUES(?,?,?,?,?,?)", p.ID, p.ChatID, p.Provider, p.NativeID, p.Model, []byte(p.Options)); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "UPDATE chats SET active_session=? WHERE id=? AND active_session=''", p.ID, p.ChatID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("provider switching is unavailable in stage 1")
	}
	return tx.Commit()
}

func (s *Store) SetSessionOptions(ctx context.Context, chat, session, model string, options json.RawMessage) error {
	if !small(model) || len(options) > MetadataBytes || !json.Valid(options) {
		return ErrInvalid
	}
	if err := chatAvailable(ctx, s.db, chat); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, "UPDATE provider_sessions SET model=?,options=? WHERE id=? AND chat_id=? AND id=(SELECT active_session FROM chats WHERE id=? AND deleting=0)", model, []byte(options), session, chat, chat)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrInvalid
	}
	return nil
}
