package foundation

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Frozen from 1bee5d98:internal/foundation/store.go, before continuation tables.
//
//go:embed testdata/schema-v4.sql
var frozenSchema4 string

func v4Fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, MarkerName), []byte(`{"format":"dinah-foundation","version":4}`), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(frozenSchema4); err != nil {
		t.Fatal(err)
	}
	return root
}

func isolatedOfflineExclusion(context.Context) (func(), error) { return func() {}, nil }

func TestSchema5FreshAndOfflineUpgrade(t *testing.T) {
	root := v4Fixture(t)
	old, err := frozenV4Open(t.Context(), root)
	if err != nil {
		t.Fatal("frozen v4 control refused its own format", err)
	}
	old.Close()
	if _, err := Open(t.Context(), root); !errors.Is(err, ErrUpgradeRequired) {
		t.Fatal(err)
	}
	if err := UpgradeOffline(t.Context(), root, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	refused := errors.New("invented active profile user")
	if err := UpgradeOffline(t.Context(), root, func(context.Context) (func(), error) { return nil, refused }); !errors.Is(err, refused) {
		t.Fatal(err)
	}
	if marker, err := profileVersion(root); err != nil || marker != 4 {
		t.Fatal(marker, err)
	}
	if err := UpgradeOffline(t.Context(), root, isolatedOfflineExclusion); err != nil {
		t.Fatal(err)
	}
	if _, err := frozenV4Open(t.Context(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal("frozen v4 reader accepted upgraded marker", err)
	}
	if marker, err := profileVersion(root); err != nil || marker != 5 {
		t.Fatal(marker, err)
	}
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version int
	if err = s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 5 {
		t.Fatal(version, err)
	}
	if err = UpgradeOffline(t.Context(), root, func(context.Context) (func(), error) { return nil, refused }); !errors.Is(err, refused) {
		t.Fatal("retry bypassed offline exclusion", err)
	}
	// Even a manually reverted marker cannot make v4 accept a v5 database.
	if err = os.WriteFile(filepath.Join(root, MarkerName), []byte(`{"format":"dinah-foundation","version":4}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = frozenV4Open(t.Context(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal("frozen v4 database gate failed", err)
	}
}

func TestSchemaUpgradeMarkerPrecedesTransactionAndResumes(t *testing.T) {
	root := v4Fixture(t)
	db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
	if err != nil {
		t.Fatal(err)
	}
	// An incompatible existing name makes new DDL fail after marker publication.
	if _, err = db.Exec("CREATE TABLE chat_history_owners(incompatible TEXT)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err = UpgradeOffline(t.Context(), root, isolatedOfflineExclusion); err == nil {
		t.Fatal("incompatible schema accepted")
	}
	if marker, e := profileVersion(root); e != nil || marker != 5 {
		t.Fatal(marker, e)
	}
	if _, err = frozenV4Open(t.Context(), root); !errors.Is(err, ErrProfileFormat) {
		t.Fatal("frozen v4 accepted interrupted upgrade", err)
	}
	if _, err = Open(t.Context(), root); !errors.Is(err, ErrUpgradeRequired) {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", filepath.Join(root, "foundation.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("DROP TABLE chat_history_owners"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err = UpgradeOffline(t.Context(), root, isolatedOfflineExclusion); err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}
