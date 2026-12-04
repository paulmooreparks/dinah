package bus

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestMentionIndexTracksTransactionAndLegacyWriters(t *testing.T) {
	b, _ := open(t)
	ctx := context.Background()
	add := func(transaction *sql.Tx, mentions, kind string) int64 {
		test := `INSERT INTO messages(created_at,kind,from_session,from_name,to_label,text,mentions) VALUES ('2026-01-01',?,'lead','Fixture','Fixture','assignment',?)`
		r, err := transaction.Exec(test, kind, mentions)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	tx, err := b.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	id := add(tx, ",Target,Target,other,", "text")
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM message_mentions WHERE message_id=?`, id).Scan(&count); err != nil || count != 2 {
		t.Fatal("mention rows not in source transaction", count, err)
	}
	if _, ok, err := b.LastAssignment(ctx, "lead", "target"); err != nil || ok {
		t.Fatal("uncommitted message became visible", ok, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := b.LastAssignment(ctx, "lead", "target"); err != nil || ok {
		t.Fatal("rolled-back mention remained", ok, err)
	}
	tx, _ = b.db.Begin()
	id = add(tx, ",Target,other,", "text")
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assert := func(member string, want bool) {
		t.Helper()
		got, ok, err := b.LastAssignment(ctx, "lead", member)
		if err != nil || ok != want || ok && got.Message != id {
			t.Fatalf("%s: %+v %v %v", member, got, ok, err)
		}
	}
	assert("target", true)
	if _, err := b.db.Exec(`UPDATE messages SET mentions=',replacement,' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	assert("target", false)
	assert("replacement", true)
	if _, err := b.db.Exec(`UPDATE messages SET kind='notice' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	assert("replacement", false)
	if _, err := b.db.Exec(`UPDATE messages SET kind='text' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	assert("replacement", true)
	if _, err := b.db.Exec(`DELETE FROM messages WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	assert("replacement", false)
}

func removeStatusMigration(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`DROP TRIGGER message_mentions_insert;
DROP TRIGGER message_mentions_update; DROP TRIGGER message_mentions_delete;
DROP TRIGGER bus_pending_delivery_insert; DROP TRIGGER bus_pending_delivery_update;
DROP TRIGGER bus_pending_delivery_delete; DROP TRIGGER bus_pending_message_update;
DROP TRIGGER bus_pending_message_insert; DROP TRIGGER bus_pending_message_delete;
DROP TABLE bus_pending_deliveries; DROP TABLE bus_room_unread;
DROP TABLE message_mentions; DROP TABLE bus_query_migrations;
DROP INDEX messages_room_time; DROP INDEX deliveries_pending_status;
PRAGMA user_version=0;`); err != nil {
		t.Fatal(err)
	}
}

func TestStatusQueryMigrationOnLargeLegacyDatabase(t *testing.T) {
	path, question := costFixture(t, 20000, true)
	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	removeStatusMigration(t, legacy)
	legacy.Close()
	start := time.Now()
	b, err := OpenAt(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("large legacy migration %s", time.Since(start))
	defer b.Close()
	got, ok, err := b.LastAssignment(context.Background(), "lead", "target")
	if err != nil || !ok || got.Message != 1 {
		t.Fatal(got, ok, err)
	}
	var rows int
	if err := b.db.QueryRow(`SELECT COUNT(*) FROM message_mentions`).Scan(&rows); err != nil || rows != 20000 {
		t.Fatal(rows, err)
	}
	if got, err := b.Room(context.Background(), "fixture"); err != nil || got.Unread != 20000 || got.NewestID != 20000 {
		t.Fatal("unread status backfill", got, err)
	}
	if got, err := b.WaitingQuestions(context.Background()); err != nil || len(got) != 1 || got[0] != question {
		t.Fatal("pending question backfill", got, err)
	}
	// The existing marker prevents another history backfill on every open.
	second, err := OpenAt(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := second.db.QueryRow(`SELECT COUNT(*) FROM message_mentions`).Scan(&rows); err != nil || rows != 20000 {
		t.Fatal(rows, err)
	}
}

func TestStatusQueryMigrationFailureRollsBack(t *testing.T) {
	b, _ := open(t)
	removeStatusMigration(t, b.db)
	// A collision fails after migration has begun creating its indexes.
	if _, err := b.db.Exec(`CREATE TABLE message_mentions(collision TEXT)`); err != nil {
		t.Fatal(err)
	}
	if err := upgradeStatusQueries(b.db); err == nil {
		t.Fatal("migration accepted incompatible table")
	}
	var count int
	if err := b.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('messages_room_time','deliveries_pending_status','bus_query_migrations')`).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed migration left partial schema", count, err)
	}
	if _, err := b.db.Exec(`DROP TABLE message_mentions`); err != nil {
		t.Fatal(err)
	}
	if err := upgradeStatusQueries(b.db); err != nil {
		t.Fatal("recovery failed", err)
	}
}

func TestMentionBackfillMatchesTriggerParsing(t *testing.T) {
	b, _ := open(t)
	for i, raw := range []string{"", ",target,", ",A,a,B,", "prefix,target,unterminated", ",,target,,", "not delimited"} {
		result, err := b.db.Exec(`INSERT INTO messages(created_at,kind,from_session,from_name,to_label,text,mentions) VALUES ('2026-01-01','text','lead','Fixture','Fixture',?,?)`, fmt.Sprint(i), raw)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := result.LastInsertId()
		if _, err := b.db.Exec(`UPDATE messages SET room=? WHERE id=?`, fmt.Sprint(i), id); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		rows, err := b.db.Query(`SELECT message_id,lead,member FROM message_mentions ORDER BY message_id,member`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var parts []string
		for rows.Next() {
			var id int64
			var lead, member string
			if err := rows.Scan(&id, &lead, &member); err != nil {
				t.Fatal(err)
			}
			parts = append(parts, fmt.Sprintf("%d %s %s", id, lead, member))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return strings.Join(parts, "\n")
	}
	want := read()
	removeStatusMigration(t, b.db)
	if err := upgradeStatusQueries(b.db); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != want {
		t.Fatalf("trigger/backfill mismatch\n%s\n%s", got, want)
	}
}
