package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// This regression uses injected exclusion facts, never the live process census.
func TestOfflineUpgradePopulatedPreservationAndResume(t *testing.T) {
	for _, interrupt := range []bool{false, true} {
		t.Run(fmt.Sprint(interrupt), func(t *testing.T) {
			root := offlineUpgradeFixture(t)
			db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			exec := func(q string) {
				t.Helper()
				if _, e := db.Exec(q); e != nil {
					t.Fatal(e)
				}
			}
			exec(`INSERT INTO chats(id,workspace,title,active_session,next_seq,workspace_key,search_title) VALUES('invented','C:/Invented','Preserve','attachment',4,'c:/invented','preserve')`)
			exec(`INSERT INTO provider_sessions(id,chat_id,provider,native_id,model,options,state) VALUES('attachment','invented','codex','invented-native','invented-model','{}','accepted')`)
			for i, role := range []string{"user", "assistant", "tool"} {
				exec(fmt.Sprintf(`INSERT INTO messages VALUES('invented',%d,'attachment','event%d','%s','text','2026-12-03T00:00:00Z',X'7B7D',1,8)`, i+1, i+1, role))
				exec(fmt.Sprintf(`INSERT INTO message_text VALUES('invented',%d,'body',0,0,X'696E76656E746564')`, i+1))
			}
			exec(`INSERT INTO message_pictures VALUES('invented',1,'invented-picture','image/png',0)`)
			files := map[string][]byte{"ui-state.json": []byte(`{"invented":"layout"}`), "settings.json": []byte(`{"invented":"settings"}`), "invented-attachment.bin": {1, 2, 3}, "invented-picture.png": {137, 80, 78, 71, 13, 10, 26, 10}}
			for name, b := range files {
				if e := os.WriteFile(filepath.Join(root, name), b, 0600); e != nil {
					t.Fatal(e)
				}
			}
			snapshot := func() map[string]string {
				t.Helper()
				out := map[string]string{}
				for _, table := range []string{"provider_sessions", "messages", "message_text", "message_pictures"} {
					rows, e := db.Query("SELECT * FROM " + table + " ORDER BY 1,2")
					if e != nil {
						t.Fatal(e)
					}
					cols, _ := rows.Columns()
					var all string
					for rows.Next() {
						v := make([]any, len(cols))
						ptr := make([]any, len(cols))
						for i := range v {
							ptr[i] = &v[i]
						}
						if e = rows.Scan(ptr...); e != nil {
							t.Fatal(e)
						}
						all += fmt.Sprintf("%#v\n", v)
					}
					if e = rows.Err(); e != nil {
						t.Fatal(e)
					}
					rows.Close()
					out[table] = all
				}
				return out
			}
			before := snapshot()
			deps := foundationUpgradeDeps{writers: func(context.Context, string) ([]upgradeWriter, error) { return nil, nil }}
			args := []string{"--profile", root, "--confirmed-offline"}
			if interrupt {
				exec(`CREATE TABLE chat_history_owners(incompatible TEXT)`)
				if e := foundationUpgrade(t.Context(), args, io.Discard, deps); e == nil {
					t.Fatal("expected interrupted conversion")
				}
				marker, _ := os.ReadFile(filepath.Join(root, "foundation-format.json"))
				if string(marker) != "{\"format\":\"dinah-foundation\",\"version\":5}\n" {
					t.Fatal(string(marker))
				}
				var version int
				db.QueryRow("PRAGMA user_version").Scan(&version)
				if version != 4 {
					t.Fatal(version)
				}
				if !reflect.DeepEqual(before, snapshot()) {
					t.Fatal("interruption changed raw rows")
				}
				exec(`DROP TABLE chat_history_owners`)
			}
			if e := foundationUpgrade(t.Context(), args, io.Discard, deps); e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(before, snapshot()) {
				t.Fatal("upgrade changed raw rows")
			}
			for name, want := range files {
				got, e := os.ReadFile(filepath.Join(root, name))
				if e != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("changed %s: %v", name, e)
				}
			}
			var version int
			db.QueryRow("PRAGMA user_version").Scan(&version)
			if version != 5 {
				t.Fatal(version)
			}
			for _, table := range []string{"display_state", "display_items", "display_versions"} {
				var n int
				if e := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}
