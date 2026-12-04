//go:build foundationfixtures

package foundation

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"modernc.org/sqlite"
)

type fixtureQueryCounter struct {
	queries atomic.Int64
	rows    atomic.Int64
	mu      sync.Mutex
	last    string
}

func (c *fixtureQueryCounter) query(sql string) {
	c.queries.Add(1)
	c.mu.Lock()
	c.last = sql
	c.mu.Unlock()
}

type fixtureCountingDriver struct {
	base    driver.Driver
	counter *fixtureQueryCounter
}

func (d fixtureCountingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}
	return &fixtureCountingConn{Conn: conn, counter: d.counter}, nil
}

type fixtureCountingConn struct {
	driver.Conn
	counter *fixtureQueryCounter
}

func (c *fixtureCountingConn) Prepare(query string) (driver.Stmt, error) {
	stmt, err := c.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	return &fixtureCountingStmt{Stmt: stmt, query: query, counter: c.counter}, nil
}
func (c *fixtureCountingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	base, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	c.counter.query(query)
	rows, err := base.QueryContext(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return &fixtureCountingRows{Rows: rows, counter: c.counter}, nil
}

type fixtureCountingStmt struct {
	driver.Stmt
	query   string
	counter *fixtureQueryCounter
}

func (s *fixtureCountingStmt) Query(args []driver.Value) (driver.Rows, error) {
	s.counter.query(s.query)
	rows, err := s.Stmt.Query(args)
	if err != nil {
		return nil, err
	}
	return &fixtureCountingRows{Rows: rows, counter: s.counter}, nil
}

type fixtureCountingRows struct {
	driver.Rows
	counter *fixtureQueryCounter
}

func (r *fixtureCountingRows) Next(values []driver.Value) error {
	err := r.Rows.Next(values)
	if err == nil {
		r.counter.rows.Add(1)
	}
	return err
}

var fixtureDriverOrdinal atomic.Int64

func TestFoundationFixtureOrderedRangeUsesOneBoundedQuery(t *testing.T) {
	for _, size := range []int64{1024, 4 << 20} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			s, root := engineFixtureStore(t)
			session := engineFixtureSession(t, s, "query-chat")
			reader, _ := FixtureGiantText(size)
			key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: "query-chat", SessionID: session, EventID: "giant", Role: "agent", Text: reader})
			if err != nil {
				t.Fatal(err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			counter := &fixtureQueryCounter{}
			name := fmt.Sprintf("foundation-fixture-counted-%d", fixtureDriverOrdinal.Add(1))
			sql.Register(name, fixtureCountingDriver{base: &sqlite.Driver{}, counter: counter})
			db, err := sql.Open(name, filepath.ToSlash(filepath.Join(root, "foundation.db")))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			counted := &Store{db: db}
			offsets := []int64{0}
			if size > ChunkBytes {
				offsets = append(offsets, int64(len(fixtureGiantPattern))*1000)
			}
			for _, offset := range offsets {
				queries, rows := counter.queries.Load(), counter.rows.Load()
				part, err := counted.ReadText(t.Context(), key, "text", offset)
				if err != nil {
					t.Fatal(err)
				}
				if len(part.Text) == 0 || len(part.Text) > ChunkBytes {
					t.Fatal("invalid bounded response")
				}
				if counter.queries.Load()-queries != 1 {
					t.Fatal("range read issued multiple SQL queries")
				}
				if counter.rows.Load()-rows > 4 {
					t.Fatal("range read consumed history-sized SQL rows")
				}
				counter.mu.Lock()
				query := strings.ToLower(counter.last)
				counter.mu.Unlock()
				if !strings.Contains(query, "order by") || !strings.Contains(query, "message_text") {
					t.Fatal("range query is not ordered text retrieval")
				}
			}
		})
	}
}

// The decorator counts queries and rows only. It records neither arguments nor
// returned content and is compiled solely into fixture tests.
var _ driver.Rows = (*fixtureCountingRows)(nil)
var _ io.Closer = (*fixtureCountingConn)(nil)
