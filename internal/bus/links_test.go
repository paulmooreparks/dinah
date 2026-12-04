package bus

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpeningOlderBusDropsLinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bus.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE links (workspace_a TEXT NOT NULL, workspace_b TEXT NOT NULL, hop_limit INTEGER NOT NULL, created_at TEXT NOT NULL,
			PRIMARY KEY (workspace_a, workspace_b), CHECK (workspace_a < workspace_b))`,
		`INSERT INTO links VALUES ('a', 'b', 10, '2026-10-29T00:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	b, err := OpenAt(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	var n int
	if err := b.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='links'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("links table survived migration: %d %v", n, err)
	}
}
