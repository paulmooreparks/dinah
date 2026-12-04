package foundation

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestRecyclePinSnapshotProgressDistinguishesPartialAndCommitted(t *testing.T) {
	s, chat, _, _, _ := workspaceFixture(t)
	entry, err := s.BeginRecycle(t.Context(), chat.ID, chat.Generation, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	pin := RecyclePin{WorkspaceID: "invented-workspace", Value: json.RawMessage(fmt.Sprintf(`{"kind":"chat","session":%q,"title":"Invented"}`, chat.ID))}
	if err = s.SaveRecyclePin(t.Context(), chat.ID, entry.Token, pin); err != nil {
		t.Fatal(err)
	}
	if err = s.CancelRecycleReservation(t.Context(), chat.ID, entry.Token); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("cancel discarded partial recovery metadata", err)
	}
	if n, e := s.ClearUnfinishedRecyclePinsBatch(t.Context(), chat.ID, entry.Token); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if err = s.MarkRecyclePinsSaved(t.Context(), chat.ID, entry.Token); err != nil {
		t.Fatal(err)
	}
	if err = s.CancelRecycleReservation(t.Context(), chat.ID, entry.Token); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("cancel accepted committed empty snapshot", err)
	}
	if _, err = s.ClearUnfinishedRecyclePinsBatch(t.Context(), chat.ID, entry.Token); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("committed snapshot marked incomplete", err)
	}
	if err = s.SaveRecyclePin(t.Context(), chat.ID, entry.Token, pin); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("committed snapshot was replaced", err)
	}
}

func TestRecycleHostMetadataUpgradesIsolatedSchema5Checkpoint(t *testing.T) {
	root := t.TempDir()
	if err := InitFresh(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(schema + retainedSchema + `CREATE TABLE chat_recycle(chat_id TEXT PRIMARY KEY REFERENCES chats(id),token TEXT NOT NULL UNIQUE,generation INTEGER NOT NULL,removed_at INTEGER NOT NULL,expires_at INTEGER NOT NULL,phase TEXT NOT NULL); PRAGMA user_version=5;`)
	if e := db.Close(); err != nil || e != nil {
		t.Fatal(err, e)
	}
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	chat, err := s.CreateChat(t.Context(), Chat{Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := s.BeginRecycle(t.Context(), chat.ID, chat.Generation, time.Now().UTC())
	if err != nil || entry.PinsSaved {
		t.Fatal(entry, err)
	}
	if err = s.MarkRecyclePinsSaved(t.Context(), chat.ID, entry.Token); err != nil {
		t.Fatal(err)
	}
}
