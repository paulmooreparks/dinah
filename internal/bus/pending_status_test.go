package bus

import (
	"context"
	"reflect"
	"testing"
)

func TestPendingStatusMatchesDeliveryAndMessageMutations(t *testing.T) {
	b, _ := open(t)
	ctx := context.Background()
	exec := func(query string) {
		t.Helper()
		if _, err := b.db.Exec(query); err != nil {
			t.Fatal(query, err)
		}
	}
	exec(`INSERT INTO rooms(name,created_at,title) VALUES ('one','2026','One'),('two','2026','Two')`)
	check := func() {
		t.Helper()
		rooms, err := b.Rooms(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, room := range rooms {
			var unread int
			var newest int64
			if err := b.db.QueryRow(`SELECT COUNT(*),COALESCE(MAX(CASE WHEN m.kind='text' THEN m.id END),0)
 FROM deliveries d JOIN messages m ON m.id=d.message_id
 WHERE d.recipient_kind=? AND m.room=? AND d.delivered_at IS NULL AND d.cancelled_at IS NULL`, humanRoom, room.Name).Scan(&unread, &newest); err != nil {
				t.Fatal(err)
			}
			if room.Unread != unread || room.NewestID != newest {
				t.Fatalf("room status differs from source joins: %+v, want %d %d", room, unread, newest)
			}
		}
		var expected []int64
		rows, err := b.db.Query(`SELECT DISTINCT d.message_id FROM deliveries d JOIN messages m ON m.id=d.message_id
 WHERE d.delivered_at IS NULL AND d.cancelled_at IS NULL AND m.kind='question' ORDER BY d.message_id`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			expected = append(expected, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got, err := b.WaitingQuestions(ctx); err != nil || !reflect.DeepEqual(got, expected) {
			t.Fatal("questions differ from source joins", got, expected, err)
		}
	}
	exec(`INSERT INTO messages(id,created_at,kind,from_name,to_label,room,text) VALUES
 (100,'2026','text','Fixture','Fixture','one','First'),
 (101,'2027','question','Fixture','Fixture','two','Question')`)
	for _, query := range []string{
		`INSERT INTO deliveries(id,message_id,recipient_kind,recipient) VALUES (100,100,'human_room','reader')`,
		`INSERT INTO deliveries(id,message_id,recipient_kind,recipient) VALUES (101,101,'session','reader')`,
		`INSERT INTO deliveries(id,message_id,recipient_kind,recipient) VALUES (102,101,'human_room','reader')`,
		`UPDATE deliveries SET delivered_at='2026' WHERE id=100`,
		`UPDATE deliveries SET delivered_at=NULL WHERE id=100`,
		`UPDATE deliveries SET cancelled_at='2026' WHERE id=100`,
		`UPDATE deliveries SET cancelled_at=NULL,recipient_kind='session' WHERE id=100`,
		`UPDATE deliveries SET recipient_kind='human_room',message_id=101 WHERE id=100`,
		`UPDATE messages SET kind='text' WHERE id=101`,
		`UPDATE messages SET room='one' WHERE id=101`,
		`UPDATE messages SET kind='question' WHERE id=101`,
		`DELETE FROM deliveries WHERE id=102`,
		`DELETE FROM messages WHERE id=101`,
		// The old schema allows a delivery whose message has not arrived yet.
		`INSERT INTO deliveries(id,message_id,recipient_kind,recipient) VALUES (103,102,'human_room','reader')`,
		`INSERT INTO messages(id,created_at,kind,from_name,to_label,room,text) VALUES (102,'2028','text','Fixture','Fixture','two','Later')`,
	} {
		exec(query)
		check()
	}
	tx, err := b.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE deliveries SET delivered_at='2029' WHERE id=103`); err != nil {
		t.Fatal(err)
	}
	var count int
	err = tx.QueryRow(`SELECT COUNT(*) FROM bus_pending_deliveries WHERE delivery_id=103`).Scan(&count)
	if err != nil || count != 0 {
		t.Fatal("pending status did not change in source transaction", count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	check()
}
