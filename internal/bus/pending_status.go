package bus

import "database/sql"

// installPendingStatus classifies pending deliveries once, rather than joining
// all unread text to messages on every question or room-state poll. It is part
// of the same immediate migration as the mentions index.
func installPendingStatus(t *sql.Tx) error {
	_, err := t.Exec(`
CREATE TABLE bus_pending_deliveries (
 delivery_id INTEGER PRIMARY KEY REFERENCES deliveries(id) ON DELETE CASCADE,
 message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 recipient_kind TEXT NOT NULL,
 room TEXT NOT NULL,
 kind TEXT NOT NULL
);
CREATE INDEX bus_pending_questions ON bus_pending_deliveries(kind,message_id);
CREATE INDEX bus_pending_room_latest ON bus_pending_deliveries(room,recipient_kind,kind,message_id DESC);
CREATE INDEX bus_pending_message ON bus_pending_deliveries(message_id);
CREATE TABLE bus_room_unread (room TEXT PRIMARY KEY, unread INTEGER NOT NULL CHECK(unread>=0));
CREATE TRIGGER bus_pending_count_insert AFTER INSERT ON bus_pending_deliveries
 WHEN NEW.recipient_kind='` + humanRoom + `' BEGIN
 INSERT INTO bus_room_unread(room,unread) VALUES (NEW.room,1)
 ON CONFLICT(room) DO UPDATE SET unread=unread+1;
END;
CREATE TRIGGER bus_pending_count_delete AFTER DELETE ON bus_pending_deliveries
 WHEN OLD.recipient_kind='` + humanRoom + `' BEGIN
 UPDATE bus_room_unread SET unread=unread-1 WHERE room=OLD.room;
 DELETE FROM bus_room_unread WHERE room=OLD.room AND unread=0;
END;
CREATE TRIGGER bus_pending_delivery_insert AFTER INSERT ON deliveries
 WHEN NEW.delivered_at IS NULL AND NEW.cancelled_at IS NULL BEGIN
 INSERT INTO bus_pending_deliveries(delivery_id,message_id,recipient_kind,room,kind)
 SELECT NEW.id,m.id,NEW.recipient_kind,m.room,m.kind FROM messages m WHERE m.id=NEW.message_id;
END;
CREATE TRIGGER bus_pending_delivery_update AFTER UPDATE OF message_id,recipient_kind,delivered_at,cancelled_at ON deliveries BEGIN
 DELETE FROM bus_pending_deliveries WHERE delivery_id=OLD.id;
 INSERT INTO bus_pending_deliveries(delivery_id,message_id,recipient_kind,room,kind)
 SELECT NEW.id,m.id,NEW.recipient_kind,m.room,m.kind FROM messages m
 WHERE m.id=NEW.message_id AND NEW.delivered_at IS NULL AND NEW.cancelled_at IS NULL;
END;
CREATE TRIGGER bus_pending_delivery_delete AFTER DELETE ON deliveries BEGIN
 DELETE FROM bus_pending_deliveries WHERE delivery_id=OLD.id;
END;
CREATE TRIGGER bus_pending_message_insert AFTER INSERT ON messages BEGIN
 INSERT INTO bus_pending_deliveries(delivery_id,message_id,recipient_kind,room,kind)
 SELECT d.id,NEW.id,d.recipient_kind,NEW.room,NEW.kind FROM deliveries d
 WHERE d.message_id=NEW.id AND d.delivered_at IS NULL AND d.cancelled_at IS NULL;
END;
CREATE TRIGGER bus_pending_message_update AFTER UPDATE OF room,kind ON messages BEGIN
 DELETE FROM bus_pending_deliveries WHERE message_id=OLD.id;
 INSERT INTO bus_pending_deliveries(delivery_id,message_id,recipient_kind,room,kind)
 SELECT d.id,NEW.id,d.recipient_kind,NEW.room,NEW.kind FROM deliveries d
 WHERE d.message_id=NEW.id AND d.delivered_at IS NULL AND d.cancelled_at IS NULL;
END;
CREATE TRIGGER bus_pending_message_delete AFTER DELETE ON messages BEGIN
 DELETE FROM bus_pending_deliveries WHERE message_id=OLD.id;
END;
INSERT INTO bus_pending_deliveries(delivery_id,message_id,recipient_kind,room,kind)
 SELECT d.id,m.id,d.recipient_kind,m.room,m.kind FROM deliveries d
 JOIN messages m ON m.id=d.message_id WHERE d.delivered_at IS NULL AND d.cancelled_at IS NULL;
`)
	return err
}
