package bus

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func TestScopedViewChangesPublishDirectWritesAndRollback(t *testing.T) {
	b, _ := open(t)
	ctx := context.Background()
	initial, err := b.ViewChanges(ctx, 0)
	if err != nil || !initial.Full {
		t.Fatal(initial, err)
	}
	before := initial.Revision
	if err := b.SetPersonName("Invented Name"); err != nil {
		t.Fatal(err)
	}
	next, err := b.ViewChanges(ctx, before)
	if err != nil || next.Identity <= initial.Identity || next.Revision <= before {
		t.Fatal("direct person write did not publish", next, err)
	}
	before = next.Revision
	if err := b.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO messages(id,created_at,kind,from_name,to_label,text,room) VALUES(1,'2026-11-30T00:00:00Z','text','invented','invented','text','room-a'),(2,'2026-11-30T00:00:00Z','text','invented','invented','text','room-b')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	next, err = b.ViewChanges(ctx, before)
	if err != nil || len(next.Rooms) != 2 {
		t.Fatal(next, err)
	}
	before = next.Revision
	if _, err := b.db.Exec(`INSERT INTO attachments(message_id,idx,path,rel,sha256,size) VALUES(1,1,'invented','invented','invented',1)`); err != nil {
		t.Fatal(err)
	}
	next, err = b.ViewChanges(ctx, before)
	if err != nil || len(next.Rooms) != 1 || next.Rooms[0].Room != "room-a" {
		t.Fatal(next, err)
	}
	before = next.Revision
	if _, err := b.db.Exec(`UPDATE attachments SET message_id=2 WHERE message_id=1`); err != nil {
		t.Fatal(err)
	}
	next, err = b.ViewChanges(ctx, before)
	if err != nil || len(next.Rooms) != 2 {
		t.Fatal("old/new room associations missing", next, err)
	}
	before = next.Revision
	refused := errors.New("invented rollback")
	if err := b.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM messages WHERE id=1`); err != nil {
			return err
		}
		return refused
	}); !errors.Is(err, refused) {
		t.Fatal(err)
	}
	next, err = b.ViewChanges(ctx, before)
	if err != nil || next.Revision != before || len(next.Rooms) != 0 {
		t.Fatal("rollback published", next, err)
	}
	if _, err := b.db.Exec(`DELETE FROM messages WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	next, err = b.ViewChanges(ctx, before)
	if err != nil || len(next.Rooms) != 1 || next.Rooms[0].Room != "room-a" {
		t.Fatal("delete lost invalidation tombstone", next, err)
	}
	before = next.Revision
	if err := b.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO deliveries(message_id,recipient_kind,recipient) VALUES(2,'human','paul')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	next, err = b.ViewChanges(ctx, before)
	if err != nil || next.Revision != before || len(next.Rooms) != 0 {
		t.Fatal("delivery-only change invalidated content", next, err)
	}
}

func TestScopedViewChangesBoundTombstonesAndReadOldConnections(t *testing.T) {
	b, _ := open(t)
	ctx := context.Background()
	initial, err := b.ViewChanges(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	// A second connection uses source tables only, as older clients do.
	other, err := sql.Open("sqlite", filepath.Join(b.dir, "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.Exec(`INSERT INTO messages(id,created_at,kind,from_name,to_label,text,room) VALUES(1,'2026-11-30T00:00:00Z','text','Invented','Invented','Text','other-client')`); err != nil {
		t.Fatal(err)
	}
	change, err := b.ViewChanges(ctx, initial.Revision)
	if err != nil || len(change.Rooms) != 1 || change.Rooms[0].Room != "other-client" || change.Rooms[0].Revision > change.Revision {
		t.Fatal(change, err)
	}
	cursor := change.Revision
	err = b.tx(ctx, func(tx *sql.Tx) error {
		for i := 0; i < retainedRoomRevisions+2; i++ {
			if _, err := tx.Exec(`UPDATE messages SET room=? WHERE id=1`, fmt.Sprintf("invented-%d", i)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := b.db.QueryRow(`SELECT COUNT(*) FROM page_room_revisions`).Scan(&count); err != nil || count != retainedRoomRevisions {
		t.Fatal(count, err)
	}
	change, err = b.ViewChanges(ctx, cursor)
	if err != nil || !change.Full || len(change.Rooms) != 0 {
		t.Fatal(change, err)
	}
	change, err = b.ViewChanges(ctx, change.Revision)
	if err != nil || change.Full || len(change.Rooms) != 0 {
		t.Fatal(change, err)
	}
}

func TestScopedViewChangesCoverDecorationAndIdentityPublishers(t *testing.T) {
	b, root := open(t)
	ctx := context.Background()
	ws := workspace(t, root, "invented")
	if _, err := b.RegisterSession(ctx, "identity-only", ws, "Mention or relay only"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.Exec(`INSERT INTO messages(id,created_at,kind,from_name,to_label,text,room) VALUES(1,'2026-11-30T00:00:00Z','text','Invented','Invented','Text','room-a')`); err != nil {
		t.Fatal(err)
	}
	current, err := b.ViewChanges(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO message_presentation(message_id,shown_text,references_json) VALUES(1,'Shown','[]')`,
		`UPDATE message_presentation SET shown_text='Changed' WHERE message_id=1`,
		`DELETE FROM message_presentation WHERE message_id=1`,
		`INSERT INTO decision_answer_origins(message_id,origin) VALUES(1,'invented')`,
		`UPDATE decision_answer_origins SET origin='changed' WHERE message_id=1`,
		`DELETE FROM decision_answer_origins WHERE message_id=1`,
	} {
		if _, err := b.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
		next, err := b.ViewChanges(ctx, current.Revision)
		if err != nil || len(next.Rooms) != 1 || next.Rooms[0].Room != "room-a" || next.Rooms[0].Revision > next.Revision {
			t.Fatal(statement, next, err)
		}
		current = next
	}
	for _, statement := range []string{
		`UPDATE sessions SET title='Renamed' WHERE id='identity-only'`,
		`UPDATE workspaces SET label='Renamed workspace'`,
	} {
		if _, err := b.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
		next, err := b.ViewChanges(ctx, current.Revision)
		if err != nil || next.Identity <= current.Identity || next.Structure <= current.Structure || len(next.Rooms) != 0 {
			t.Fatal(statement, next, err)
		}
		current = next
	}
	for _, statement := range []string{
		`INSERT INTO rooms(name,created_at,title) VALUES('room-a','2026-11-30','Invented')`,
		`UPDATE rooms SET title='Renamed room' WHERE name='room-a'`,
		`UPDATE rooms SET name='room-b' WHERE name='room-a'`,
		`DELETE FROM rooms WHERE name='room-b'`,
	} {
		if _, err := b.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
		next, err := b.ViewChanges(ctx, current.Revision)
		if err != nil || next.Structure <= current.Structure || len(next.Rooms) == 0 {
			t.Fatal(statement, next, err)
		}
		current = next
	}
}
