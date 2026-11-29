package bus

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modernc.org/sqlite/vfs"
)

// The documented read-only VFS accepts an fs.FS. Counting its reads measures
// requested database-file bytes independently of the OS cache or process I/O.
type countedBusFS struct {
	root string
	read atomic.Int64
}

func (f *countedBusFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	x, err := os.Open(filepath.Join(f.root, filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	return &countedBusFile{File: x, read: &f.read}, nil
}

type countedBusFile struct {
	*os.File
	read *atomic.Int64
}

func (f *countedBusFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	f.read.Add(int64(n))
	return n, err
}

func costFixture(t *testing.T, rows int, pending ...bool) (string, int64) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bus.db")
	b, err := OpenAt(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	tx, err := b.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO rooms(name,created_at,title) VALUES ('fixture','2026-01-01T00:00:00Z','Fixture')`); err != nil {
		t.Fatal(err)
	}
	message, err := tx.Prepare(`INSERT INTO messages(created_at,kind,from_session,from_name,to_label,room,text,mentions) VALUES (?,'text','lead','Fixture','Fixture','fixture',?,?)`)
	if err != nil {
		t.Fatal(err)
	}
	defer message.Close()
	delivery, err := tx.Prepare(`INSERT INTO deliveries(message_id,recipient_kind,recipient,delivered_at) VALUES (?,?,?,?)`)
	if err != nil {
		t.Fatal(err)
	}
	defer delivery.Close()
	text := strings.Repeat("invented", 1024)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < rows; i++ {
		mentions := ",other,"
		if i == 0 {
			mentions = ",target,"
		}
		result, err := message.Exec(start.Add(time.Duration(i)*time.Second).Format(time.RFC3339), text, mentions)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := result.LastInsertId()
		for j := 0; j < 4; j++ {
			var delivered any = "2026-01-01T00:00:00Z"
			if len(pending) != 0 && pending[0] && j == 0 {
				delivered = nil
			}
			if _, err := delivery.Exec(id, humanRoom, fmt.Sprintf("reader-%d", j), delivered); err != nil {
				t.Fatal(err)
			}
		}
	}
	result, err := tx.Exec(`INSERT INTO messages(created_at,kind,from_name,to_label,text) VALUES ('2027-01-01T00:00:00Z',?,'Fixture','Fixture','Question')`, QuestionKind)
	if err != nil {
		t.Fatal(err)
	}
	question, _ := result.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO deliveries(message_id,recipient_kind,recipient) VALUES (?,'session','waiting')`, question); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode=DELETE`); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	return path, question
}

func TestBusStatusReadCostDoesNotGrowWithHistory(t *testing.T) {
	ctx := context.Background()
	for _, size := range []struct {
		name    string
		rows    int
		minimum int64
		pending bool
	}{{"small", 1000, 0, false}, {"large", 20000, 140 << 20, false}, {"large-pending", 20000, 140 << 20, true}} {
		t.Run(size.name, func(t *testing.T) {
			path, question := costFixture(t, size.rows, size.pending)
			info, err := os.Stat(path)
			if err != nil || info.Size() < size.minimum {
				t.Fatalf("fixture too small: %v %v", info, err)
			}
			counter := &countedBusFS{root: filepath.Dir(path)}
			name, filesystem, err := vfs.New(counter)
			if err != nil {
				t.Fatal(err)
			}
			defer filesystem.Close()
			db, err := sql.Open("sqlite", "file:bus.db?vfs="+name)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if _, err := db.Exec(`PRAGMA cache_size=-256`); err != nil {
				t.Fatal(err)
			}
			b := &Bus{db: db}
			queries := []struct {
				name   string
				budget int64
				run    func() error
			}{
				{"Rooms", 256 << 10, func() error {
					got, err := b.Rooms(ctx)
					unread := 0
					if size.pending {
						unread = size.rows
					}
					if err == nil && (len(got) != 1 || got[0].Unread != unread || got[0].LastAt == "") {
						return fmt.Errorf("wrong rooms: %+v", got)
					}
					return err
				}},
				{"LastAssignment", 128 << 10, func() error {
					got, ok, err := b.LastAssignment(ctx, "lead", "target")
					if err == nil && (!ok || got.Message != 1) {
						return fmt.Errorf("wrong assignment: %+v %v", got, ok)
					}
					return err
				}},
				{"WaitingQuestions", 64 << 10, func() error {
					got, err := b.WaitingQuestions(ctx)
					if err == nil && (len(got) != 1 || got[0] != question) {
						return fmt.Errorf("wrong questions: %v", got)
					}
					return err
				}},
			}
			for _, query := range queries {
				t.Run(query.name, func(t *testing.T) {
					for pass := 0; pass < 2; pass++ {
						before := counter.read.Load()
						if err := query.run(); err != nil {
							t.Fatal(err)
						}
						bytes := counter.read.Load() - before
						t.Logf("database=%d pass=%d read=%d budget=%d", info.Size(), pass, bytes, query.budget)
						if bytes > query.budget {
							t.Fatalf("status call reads message history: %d bytes exceeds %d", bytes, query.budget)
						}
					}
				})
			}
		})
	}
}
