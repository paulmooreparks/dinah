package foundation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func TestHistoricalEdgeOfflineUpgradeResumesBoundedMetadataBatches(t *testing.T) {
	s, _, _, _, _ := workspaceFixture(t)
	root := s.root
	for i := 0; i < 65; i++ {
		source, destination := fmt.Sprintf("old-source-%03d", i), fmt.Sprintf("old-destination-%03d", i)
		for _, id := range []string{source, destination} {
			if _, err := s.CreateChat(t.Context(), Chat{ID: id, Workspace: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.db.Exec("INSERT INTO workspace_continuations(source,destination,through_seq) VALUES(?,?,?)", source, destination, i); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`ALTER TABLE workspace_continuations RENAME TO old_destination_edges; CREATE TABLE workspace_continuations(source TEXT PRIMARY KEY REFERENCES chats(id),destination TEXT NOT NULL UNIQUE REFERENCES chats(id),through_seq INTEGER NOT NULL CHECK(through_seq>=0)); INSERT INTO workspace_continuations SELECT source,destination,through_seq FROM old_destination_edges; DROP TABLE old_destination_edges;`)
	if err != nil {
		t.Fatal(err)
	}
	if opened, e := Open(t.Context(), root); !errors.Is(e, ErrUpgradeRequired) {
		if opened != nil {
			opened.Close()
		}
		t.Fatal("startup silently converted old edge keys", e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	err = upgradeHistoricalEdges(ctx, db, cancel)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("interrupted metadata conversion did not stop", err)
	}
	var copied, original int
	if err = db.QueryRow("SELECT count(*) FROM workspace_continuations_v5_edges").Scan(&copied); err != nil || copied != 32 {
		t.Fatal(copied, err)
	}
	if err = db.QueryRow("SELECT count(*) FROM workspace_continuations").Scan(&original); err != nil || original != 65 {
		t.Fatal("old metadata changed before final swap", original, err)
	}
	if err = UpgradeOffline(t.Context(), root, func(context.Context) (func(), error) { return func() {}, nil }); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	var count int
	if err = opened.db.QueryRow("SELECT count(*) FROM workspace_continuations WHERE through_seq=CAST(substr(destination,-3) AS INTEGER)").Scan(&count); err != nil || count != 65 {
		t.Fatal("conversion lost edges or fences", count, err)
	}
	if old, e := historicalEdgesNeedUpgrade(t.Context(), opened.db); e != nil || old {
		t.Fatal(old, e)
	}
}
