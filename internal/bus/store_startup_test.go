package bus

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func TestBusSchemaConcurrentPreparation(t *testing.T) {
	name := filepath.Join(t.TempDir(), "bus.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	start := make(chan struct{})
	errors := make(chan error, 4)
	var work sync.WaitGroup
	for n := 0; n < cap(errors); n++ {
		work.Add(1)
		go func() {
			defer work.Done()
			<-start
			store, err := OpenAt(name)
			if err == nil {
				err = store.Close()
			}
			errors <- err
		}()
	}
	close(start)
	work.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal("concurrent schema preparation failed", err)
		}
	}
	store, err := OpenAt(name)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var version int
	if err := store.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != busSchemaVersion {
		t.Fatal("concurrent preparation did not publish the supported version", version, err)
	}
}

func TestInitialBusSchemaRollsBackOnFailure(t *testing.T) {
	name := filepath.Join(t.TempDir(), "bus.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(name))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE messages(id INTEGER PRIMARY KEY); INSERT INTO messages(id) VALUES(17)`); err != nil {
		t.Fatal(err)
	}
	if store, err := OpenAt(name); err == nil {
		store.Close()
		t.Fatal("incompatible schema was accepted")
	}
	var tables, rows int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM messages WHERE id=17`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if tables != 1 || rows != 1 {
		t.Fatal("failed schema preparation left partial tables or changed existing rows")
	}
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 0 {
		t.Fatal("failed preparation published a schema version", version, err)
	}
}

func TestBusSchemaVersionRefusalAndMatchingOpen(t *testing.T) {
	name := filepath.Join(t.TempDir(), "bus.db")
	store, err := OpenAt(name)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	observer, err := sql.Open("sqlite", "file:"+filepath.ToSlash(name))
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	observer.SetMaxOpenConns(1)
	var version, before, after int
	if err := observer.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != busSchemaVersion {
		t.Fatal("successful preparation did not publish the supported version", version, err)
	}
	if err := observer.QueryRow(`PRAGMA data_version`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	store, err = OpenAt(name)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if err := observer.QueryRow(`PRAGMA data_version`).Scan(&after); err != nil || before != after {
		t.Fatal("matching-version open committed database changes", before, after, err)
	}
	if _, err := observer.Exec(`PRAGMA user_version=999`); err != nil {
		t.Fatal(err)
	}
	if store, err := OpenAt(name); err == nil {
		store.Close()
		t.Fatal("newer schema version was accepted")
	}
	if err := observer.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 999 {
		t.Fatal("unsupported schema version was overwritten", version, err)
	}
}

func TestExistingVersionOneDatabaseAddsTeamInstructions(t *testing.T) {
	name := filepath.Join(t.TempDir(), "bus.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + subagentSchema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := upgrade(db); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := publishBusSchemaVersion(db); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := OpenAt(name)
	if err != nil {
		t.Fatal(err)
	}
	const want = "Follow the team rules."
	if err := store.SetTeamInstructions(context.Background(), "lead-1", want); err != nil {
		store.Close()
		t.Fatal(err)
	}
	got, err := store.TeamInstructions(context.Background(), "lead-1")
	if err != nil {
		store.Close()
		t.Fatal(err)
	}
	if got != want {
		store.Close()
		t.Fatalf("TeamInstructions = %q, want %q", got, want)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	observer, err := sql.Open("sqlite", "file:"+filepath.ToSlash(name))
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	observer.SetMaxOpenConns(1)
	var before, after int
	if err := observer.QueryRow(`PRAGMA data_version`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	store, err = OpenAt(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := observer.QueryRow(`PRAGMA data_version`).Scan(&after); err != nil || before != after {
		t.Fatal("subsequent open committed database changes", before, after, err)
	}
}

// BenchmarkOpenAtStartup separates initial schema creation from reopening the
// same database. Neither case contains chat or message fixtures.
func BenchmarkOpenAtStartup(b *testing.B) {
	b.Run("fresh", func(b *testing.B) {
		root := b.TempDir()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			store, err := OpenAt(filepath.Join(root, fmt.Sprintf("bus-%d.db", n)))
			if err != nil {
				b.Fatal(err)
			}
			if err := store.Close(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("existing", func(b *testing.B) {
		name := filepath.Join(b.TempDir(), "bus.db")
		store, err := OpenAt(name)
		if err != nil {
			b.Fatal(err)
		}
		if err := store.Close(); err != nil {
			b.Fatal(err)
		}
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			store, err := OpenAt(name)
			if err != nil {
				b.Fatal(err)
			}
			if err := store.Close(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
