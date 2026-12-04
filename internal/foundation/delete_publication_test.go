package foundation

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"modernc.org/sqlite"
)

// The gate fixes the interleaving at transaction entry, without timing guesses.
type deletePublicationDriver struct {
	entered chan struct{}
	release chan struct{}
}

func (d deletePublicationDriver) Open(name string) (driver.Conn, error) {
	c, err := new(sqlite.Driver).Open(name)
	if err != nil {
		return nil, err
	}
	return deletePublicationConn{Conn: c, gate: d}, nil
}

type deletePublicationConn struct {
	driver.Conn
	gate deletePublicationDriver
}

func (c deletePublicationConn) Begin() (driver.Tx, error) {
	close(c.gate.entered)
	<-c.gate.release
	return c.Conn.Begin()
}

var deletePublicationID atomic.Int64

func TestDeletePictureCleanupBeforeIndependentPublisherTransaction(t *testing.T) {
	s, c := newTestStore(t)
	key, _, err := s.StartMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "picture", Role: "you"})
	if err != nil {
		t.Fatal(err)
	}
	const body = "invented resource published through independent connection"
	digest := sha256.Sum256([]byte(body))
	hash := hex.EncodeToString(digest[:])
	dir := filepath.Join(s.root, "pictures")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, hash), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	gate := deletePublicationDriver{entered: make(chan struct{}), release: make(chan struct{})}
	name := fmt.Sprintf("foundation-delete-publication-%d", deletePublicationID.Add(1))
	sql.Register(name, gate)
	db, err := sql.Open(name, filepath.ToSlash(filepath.Join(s.root, "foundation.db"))+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(10000)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	other := &Store{root: s.root, db: db}
	defer other.Close()
	done := make(chan error, 1)
	go func() {
		_, e := other.AddPicture(context.Background(), key, "image/png", strings.NewReader(body))
		done <- e
	}()
	<-gate.entered
	cleanupErr := s.removeUnreferencedPictures(t.Context())
	close(gate.release)
	publishErr := <-done
	if cleanupErr != nil || publishErr != nil {
		t.Fatal(cleanupErr, publishErr)
	}
	file, err := s.OpenPicture(t.Context(), key, hash)
	if err != nil {
		t.Fatal("publication left a reference without its file", err)
	}
	data, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(data) != body {
		t.Fatal("published file content changed", err)
	}
	if err = s.removeUnreferencedPictures(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, hash)); err != nil {
		t.Fatal("referenced resource erased", err)
	}
}

func TestDeleteIndependentHandleHonorsDurableExclusion(t *testing.T) {
	s, c := newTestStore(t)
	other, err := Open(t.Context(), s.root)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err = s.beginChatDelete(t.Context(), c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
	if _, err = other.Chat(t.Context(), c.ID); err != ErrChatDeleting {
		t.Fatal(err)
	}
	if _, err = other.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "late", Role: "you", Text: strings.NewReader("must refuse")}); err != ErrChatDeleting {
		t.Fatal(err)
	}
	if err = other.DeleteChat(t.Context(), c.ID, c.Generation); err != nil {
		t.Fatal(err)
	}
}
