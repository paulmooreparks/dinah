package bus

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const viewRoomLimit = 256
const retainedRoomRevisions = 4096

type RoomContentRevision struct {
	Room     string `json:"room"`
	Revision int64  `json:"revision"`
}
type ViewChangeSet struct {
	Counter   int64                 `json:"counter"`
	Revision  int64                 `json:"revision"`
	Structure int64                 `json:"structure"`
	Identity  int64                 `json:"identity"`
	Scoped    bool                  `json:"scoped"`
	Full      bool                  `json:"full"`
	Rooms     []RoomContentRevision `json:"rooms"`
}

// ViewChanges captures its high-water mark and scopes in one SQLite statement.
// A bounded projection retains deletion scopes until its floor advances; an
// older cursor receives an explicit full invalidation instead of missing rows.
func (b *Bus) ViewChanges(ctx context.Context, after int64) (ViewChangeSet, error) {
	out := ViewChangeSet{Scoped: true, Rooms: []RoomContentRevision{}}
	rows, err := b.db.QueryContext(ctx, `SELECT c.counter,v.revision,v.structure,v.identity,v.floor,COALESCE(r.room,''),COALESCE(r.revision,0)
 FROM changes c CROSS JOIN page_view_clock v LEFT JOIN
 (SELECT room,revision FROM page_room_revisions WHERE revision>? ORDER BY revision LIMIT ?) r ON 1=1
 WHERE c.id=1 AND v.id=1`, after, viewRoomLimit+1)
	if err != nil {
		return ViewChangeSet{}, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		found = true
		var floor int64
		var room RoomContentRevision
		if err := rows.Scan(&out.Counter, &out.Revision, &out.Structure, &out.Identity, &floor, &room.Room, &room.Revision); err != nil {
			return ViewChangeSet{}, err
		}
		out.Full = after <= 0 || after < floor || after > out.Revision
		if room.Room != "" {
			out.Rooms = append(out.Rooms, room)
		}
	}
	if err := rows.Err(); err != nil {
		return ViewChangeSet{}, err
	}
	if !found {
		return ViewChangeSet{}, fmt.Errorf("page view revision is unavailable")
	}
	if len(out.Rooms) > viewRoomLimit {
		out.Full = true
	}
	if out.Full {
		out.Rooms = nil
	}
	return out, nil
}

func upgradeViewChanges(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var ready int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM bus_query_migrations WHERE name='page-views-v1'`).Scan(&ready); err != nil {
		return err
	}
	if ready != 0 {
		return tx.Commit()
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS page_view_clock(id INTEGER PRIMARY KEY CHECK(id=1),revision INTEGER NOT NULL,structure INTEGER NOT NULL,identity INTEGER NOT NULL,floor INTEGER NOT NULL);
 INSERT OR IGNORE INTO page_view_clock VALUES(1,1,1,1,0);
 CREATE TABLE IF NOT EXISTS page_room_revisions(room TEXT PRIMARY KEY,revision INTEGER NOT NULL) WITHOUT ROWID;
 CREATE INDEX IF NOT EXISTS page_room_revision_order ON page_room_revisions(revision,room);
 CREATE TRIGGER IF NOT EXISTS page_room_revision_bound AFTER INSERT ON page_room_revisions
 WHEN (SELECT COUNT(*) FROM page_room_revisions)>4096 BEGIN
 UPDATE page_view_clock SET floor=MAX(floor,(SELECT MIN(revision) FROM page_room_revisions));
 DELETE FROM page_room_revisions WHERE room=(SELECT room FROM page_room_revisions ORDER BY revision,room LIMIT 1);
 END;`); err != nil {
		return err
	}
	bump := `UPDATE page_view_clock SET revision=revision+1 WHERE id=1;`
	room := func(expr string) string {
		return `INSERT INTO page_room_revisions(room,revision) SELECT ` + expr + `,revision FROM page_view_clock WHERE id=1 AND COALESCE(` + expr + `,'')<>'' ON CONFLICT(room) DO UPDATE SET revision=excluded.revision;`
	}
	install := func(name, table, event, when, body string) error {
		q := `CREATE TRIGGER IF NOT EXISTS page_views_` + name + ` AFTER ` + event + ` ON ` + table
		if when != "" {
			q += ` WHEN ` + when
		}
		q += ` BEGIN ` + bump + body + ` END;`
		_, err := tx.Exec(q)
		return err
	}
	for _, table := range []string{"messages", "attachments", "message_presentation", "decision_answer_origins"} {
		for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
			var body string
			association := func(prefix string) string {
				if table == "messages" {
					return prefix + `.room`
				}
				return `(SELECT room FROM messages WHERE id=` + prefix + `.message_id)`
			}
			if event != "INSERT" {
				body += room(association("OLD"))
			}
			if event != "DELETE" {
				body += room(association("NEW"))
			}
			if err := install(table+"_"+strings.ToLower(event), table, event, "", body); err != nil {
				return err
			}
		}
	}
	structural := `UPDATE page_view_clock SET structure=revision WHERE id=1;`
	identity := `UPDATE page_view_clock SET identity=revision,structure=revision WHERE id=1;`
	for _, spec := range []struct{ table, columns, changed string }{
		{"sessions", "id,title,workspace,removed_at", "NEW.id IS NOT OLD.id OR NEW.title IS NOT OLD.title OR NEW.workspace IS NOT OLD.workspace OR NEW.removed_at IS NOT OLD.removed_at"},
		{"workspaces", "key,path,name,label", "NEW.key IS NOT OLD.key OR NEW.path IS NOT OLD.path OR NEW.name IS NOT OLD.name OR NEW.label IS NOT OLD.label"},
	} {
		for _, event := range []string{"INSERT", "DELETE"} {
			if err := install(spec.table+"_"+strings.ToLower(event), spec.table, event, "", identity); err != nil {
				return err
			}
		}
		if err := install(spec.table+"_update", spec.table, "UPDATE OF "+spec.columns, spec.changed, identity); err != nil {
			return err
		}
	}
	for _, table := range []string{"room_members", "team_members"} {
		for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
			if err := install(table+"_"+strings.ToLower(event), table, event, "", structural); err != nil {
				return err
			}
		}
	}
	for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
		op := event
		when := ""
		if event == "UPDATE" {
			op = "UPDATE OF name,title,lead"
			when = "NEW.name IS NOT OLD.name OR NEW.title IS NOT OLD.title OR NEW.lead IS NOT OLD.lead"
		}
		body := structural
		if event != "INSERT" {
			body += room("OLD.name")
		}
		if event != "DELETE" {
			body += room("NEW.name")
		}
		if err := install("rooms_"+strings.ToLower(event), "rooms", op, when, body); err != nil {
			return err
		}
	}
	for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
		when := ""
		if event == "UPDATE" {
			when = "NEW.name IS NOT OLD.name"
		}
		if err := install("person_"+strings.ToLower(event), "person", event, when, `UPDATE page_view_clock SET identity=revision WHERE id=1;`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO bus_query_migrations(name) VALUES('page-views-v1')`); err != nil {
		return err
	}
	return tx.Commit()
}
