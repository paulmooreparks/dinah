package foundation

import (
	"context"
	"testing"
	"time"
)

func TestDisplayDemandPausesAndResumesOnlyReachableHistory(t *testing.T) {
	s, source := newTestStore(t)
	for i := 0; i < 20; i++ {
		appendDisplayFixture(t, s, source.ID, "agent", "Invented retained reply", nil)
	}
	owner, err := s.CreateChat(t.Context(), Chat{ID: "invented-owner", Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	// This invented metadata fixture retains an older fenced prefix while the
	// source also has a later tail. Visibility exclusion models bin reservation.
	if _, err = s.db.Exec(`INSERT INTO workspace_continuations(source,destination,through_seq) VALUES(?,?,13)`, source.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO chat_history_owners(owner_chat,segment_chat,ordinal,through_seq) VALUES(?,?,0,13)`, owner.ID, source.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE chats SET visible=0,head=0 WHERE id=?`, source.ID); err != nil {
		t.Fatal(err)
	}
	enableTestDisplay(t, s)
	first, err := s.BackfillDisplayBatch(t.Context(), source.ID)
	if err != nil || first.Rows != 8 || first.Through != 8 || !first.More {
		t.Fatal(first, err)
	}
	if _, err = s.db.Exec(`UPDATE chats SET visible=0 WHERE id=?`, owner.ID); err != nil {
		t.Fatal(err)
	}
	paused, err := s.BackfillDisplayBatch(t.Context(), source.ID)
	if err != nil || !paused.Paused || paused.Rows != 0 || paused.Error != "" {
		t.Fatal(paused, err)
	}
	var pending bool
	var through int64
	if err = s.db.QueryRow(`SELECT pending,through_seq FROM display_state WHERE chat_id=?`, source.ID).Scan(&pending, &through); err != nil || pending || through != 8 {
		t.Fatal(pending, through, err)
	}
	done := make(chan struct{}, 1)
	stop, err := s.StartDisplayProjection(t.Context(), func(id string) {
		if id == source.ID {
			select {
			case done <- struct{}{}:
			default:
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if _, err = s.db.Exec(`UPDATE chats SET visible=1 WHERE id=?`, owner.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.RefreshDisplayOwner(t.Context(), owner.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("restored demand did not wake the owned worker")
	}
	stop()
	if err = s.db.QueryRow(`SELECT pending,through_seq FROM display_state WHERE chat_id=?`, source.ID).Scan(&pending, &through); err != nil || pending || through != 13 {
		t.Fatal(pending, through, err)
	}
	var tail int
	if err = s.db.QueryRow(`SELECT count(*) FROM display_versions WHERE chat_id=? AND source_seq>13`, source.ID).Scan(&tail); err != nil || tail != 0 {
		t.Fatal("unreachable tail rebuilt", tail, err)
	}
	if s.display.enabled.Load() {
		t.Fatal("stopped worker retained capture hooks")
	}
}

func TestDisplayReadSegmentScopeCannotWidenOrEscape(t *testing.T) {
	s, c := newTestStore(t)
	enableTestDisplay(t, s)
	key := appendDisplayFixture(t, s, c.ID, "agent", "Invented scoped reply", nil)
	var escaped context.Context
	err := s.WithHistorySegmentRead(t.Context(), c.ID, c.ID, key.Seq, func(ctx context.Context) error {
		escaped = ctx
		if _, err := s.ReadDisplayItems(ctx, c.ID, key.Seq, 0, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ReadDisplayText(ctx, key, key.Seq, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ReadDisplayItems(ctx, c.ID, key.Seq+1, 0, 1); err == nil {
			t.Fatal("derived page widened its frame")
		}
		if _, err := s.ReadDisplayHistory(ctx, c.ID, "", 1); err == nil {
			t.Fatal("segment frame escaped into all history")
		}
		if _, err := s.ReadHistoryPrompts(ctx, c.ID, "", 0, 0, false); err == nil {
			t.Fatal("segment frame escaped into prompt inventory")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ReadDisplayItems(escaped, c.ID, key.Seq, 0, 1); err == nil {
		t.Fatal("expired frame remained readable")
	}
}
