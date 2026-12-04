package foundation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"studio/internal/layout"
)

var ErrHandoffDenied = errors.New("the requested file is not the active committed handoff export")

//go:embed handoff_read.go
var HandoffReadSource []byte

type HandoffExport struct {
	Name    string
	Through int64
	Bytes   int64
	SHA256  string
}

// ActiveHandoffPath resolves metadata only. It opens no filesystem object and
// grants no read authority; OpenActiveHandoff must validate again after consent.
func (s *Store) ActiveHandoffPath(ctx context.Context, chat, session string, generation int64) (string, error) {
	c, err := s.Chat(ctx, chat)
	if err != nil {
		return "", err
	}
	if c.ActiveSessionID != session || c.Generation != generation {
		return "", ErrSwitchChanged
	}
	var meta HandoffExport
	err = s.db.QueryRowContext(ctx, "SELECT export_name,export_through,export_bytes,export_sha256 FROM provider_sessions WHERE id=? AND chat_id=?", session, chat).Scan(&meta.Name, &meta.Through, &meta.Bytes, &meta.SHA256)
	if err != nil {
		return "", ErrHandoffDenied
	}
	if meta.Name != handoffPrefix(chat, session)+fmt.Sprint(meta.Through)+".md" || meta.Through < 0 || meta.Bytes < 0 || len(meta.SHA256) != sha256.Size*2 {
		return "", ErrHandoffDenied
	}
	if _, err = hex.DecodeString(meta.SHA256); err != nil {
		return "", ErrHandoffDenied
	}
	return filepath.Abs(filepath.Join(s.root, "history-exports", meta.Name))
}

// OpenActiveHandoff requires the caller's native attachment read lease. It
// never acquires switchLocks, which a concurrent lifecycle drain may hold.
// The caller owns the returned read-only file and must close it.
func (s *Store) OpenActiveHandoff(ctx context.Context, chat, session string, generation int64, requestedPath string) (file *os.File, meta HandoffExport, err error) {
	if chat == "" || session == "" || !small(chat) || !small(session) || generation < 1 || !filepath.IsAbs(requestedPath) {
		return nil, meta, ErrInvalid
	}
	file, meta, err = s.openRecordedHandoff(ctx, chat, session, generation, requestedPath)
	if err != nil {
		return nil, meta, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, file.Close())
			file = nil
		}
	}()
	// All SQL and writer locks have ended before reading the body.
	hash := sha256.New()
	var n int64
	n, err = io.CopyBuffer(hash, handoffContextReader{ctx: ctx, reader: file}, make([]byte, 32<<10))
	if err != nil {
		return file, meta, err
	}
	want, decodeErr := hex.DecodeString(meta.SHA256)
	if decodeErr != nil || n != meta.Bytes || !bytes.Equal(want, hash.Sum(nil)) {
		return file, meta, ErrHandoffDenied
	}
	if err = ctx.Err(); err != nil {
		return file, meta, err
	}
	_, err = file.Seek(0, io.SeekStart)
	return file, meta, err
}

type handoffContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r handoffContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

// openRecordedHandoff confines validation and the open to a short immediate
// transaction. Hashing, streaming and host callbacks must remain outside it.
func (s *Store) openRecordedHandoff(ctx context.Context, chat, session string, generation int64, requestedPath string) (file *os.File, meta HandoffExport, err error) {
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, meta, err
	}
	defer tx.Rollback()
	var currentSession string
	var currentGeneration int64
	var deleting bool
	err = tx.QueryRowContext(ctx, "SELECT active_session,generation,deleting FROM chats WHERE id=?", chat).Scan(&currentSession, &currentGeneration, &deleting)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, meta, ErrHandoffDenied
	}
	if err != nil {
		return nil, meta, err
	}
	if deleting {
		return nil, meta, ErrChatDeleting
	}
	if currentSession != session || currentGeneration != generation {
		return nil, meta, ErrSwitchChanged
	}
	err = tx.QueryRowContext(ctx, "SELECT export_name,export_through,export_bytes,export_sha256 FROM provider_sessions WHERE id=? AND chat_id=?", session, chat).Scan(&meta.Name, &meta.Through, &meta.Bytes, &meta.SHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, meta, ErrHandoffDenied
	}
	if err != nil {
		return nil, meta, err
	}
	wantName := handoffPrefix(chat, session) + fmt.Sprint(meta.Through) + ".md"
	if meta.Name != wantName || meta.Through < 0 || meta.Bytes < 0 || len(meta.SHA256) != sha256.Size*2 {
		return nil, meta, ErrHandoffDenied
	}
	if _, err = hex.DecodeString(meta.SHA256); err != nil {
		return nil, meta, ErrHandoffDenied
	}
	expectedPath, err := filepath.Abs(filepath.Join(s.root, "history-exports", meta.Name))
	if err != nil || !layout.SamePath(expectedPath, requestedPath) {
		return nil, meta, ErrHandoffDenied
	}
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, meta, err
	}
	defer root.Close()
	exports, err := root.OpenRoot("history-exports")
	if err != nil {
		return nil, meta, err
	}
	defer exports.Close()
	file, err = exports.Open(meta.Name)
	if err != nil {
		return nil, meta, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, file.Close())
			file = nil
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return file, meta, err
	}
	if !info.Mode().IsRegular() || info.Size() != meta.Bytes {
		return file, meta, ErrHandoffDenied
	}
	err = tx.Commit()
	return file, meta, err
}
