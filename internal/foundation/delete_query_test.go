//go:build foundationfixtures

package foundation

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"modernc.org/sqlite"
)

func TestDeleteGuardKeepsRangeQueryIndexedWithoutBodySort(t *testing.T) {
	s, c := newTestStore(t)
	key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: "session-one", EventID: "range", Role: "you", Text: strings.NewReader("invented range")})
	if err != nil {
		t.Fatal(err)
	}
	counter := &fixtureQueryCounter{}
	name := fmt.Sprintf("foundation-delete-range-%d", fixtureDriverOrdinal.Add(1))
	sql.Register(name, fixtureCountingDriver{base: &sqlite.Driver{}, counter: counter})
	db, err := sql.Open(name, filepath.ToSlash(filepath.Join(s.root, "foundation.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	counted := &Store{db: db}
	if _, err = counted.ReadText(t.Context(), key, "text", 0); err != nil {
		t.Fatal(err)
	}
	counter.mu.Lock()
	query := counter.last
	counter.mu.Unlock()
	rows, err := db.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, key.Seq, "text", key.Seq, "text", int64(0), key.ChatID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	indexed := false
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err = rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		t.Log(detail)
		if strings.Contains(detail, "USE TEMP B-TREE") {
			t.Fatal("range read sorts unbounded text bodies")
		}
		indexed = indexed || strings.Contains(detail, "text_range")
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !indexed {
		t.Fatal("range index was not used")
	}
}
