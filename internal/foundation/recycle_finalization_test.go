package foundation

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

func recordInventedNativeResults(t *testing.T, s *Store, entry RecycleEntry) {
	t.Helper()
	after := ""
	for {
		page, err := s.RecycleAttachments(t.Context(), entry.ChatID, entry.Token, after, 32)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			return
		}
		for _, member := range page {
			if err = s.RecordRecycleNativeResult(t.Context(), entry.ChatID, entry.Token, member.SessionID, RecycleNativeResult{Deletion: "unsupported", CopyRemains: true, Reason: "Invented provider result"}); err != nil {
				t.Fatal(err)
			}
			after = member.SessionID
		}
	}
}

func finishRecycleMetadata(t *testing.T, s *Store, entry RecycleEntry) {
	t.Helper()
	for i := 0; i < 20; i++ {
		done, err := s.FinalizeRecycleBatch(t.Context(), entry.ChatID, entry.Token)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
	}
	t.Fatal("metadata finalization did not finish")
}

func TestRecycleFinalErasureOrdersRetainOtherBinOwners(t *testing.T) {
	for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		t.Run(strings.Join([]string{string(rune('A' + order[0])), string(rune('A' + order[1])), string(rune('A' + order[2]))}, ""), func(t *testing.T) {
			s, chats, _, _ := historyChainFixture(t)
			now := time.Now().UTC()
			entries := make([]RecycleEntry, 3)
			for i, chat := range chats {
				var err error
				entries[i], err = s.BeginRecycle(t.Context(), chat.ID, 1, now)
				if err != nil {
					t.Fatal(err)
				}
				if err = s.AdvanceRecycle(t.Context(), chat.ID, entries[i].Token, "retaining", "retained", now); err != nil {
					t.Fatal(err)
				}
			}
			remaining := []bool{true, true, true}
			for _, index := range order {
				entry := entries[index]
				if err := s.BeginRecycleFinalization(t.Context(), entry.ChatID, entry.Token, RecycleDeleteNow, now); err != nil {
					t.Fatal(err)
				}
				if _, err := s.FinalizeRecycleBatch(t.Context(), entry.ChatID, entry.Token); !errors.Is(err, ErrRecycleChanged) {
					t.Fatal("ownership released before native outcomes", err)
				}
				recordInventedNativeResults(t, s, entry)
				finishRecycleMetadata(t, s, entry)
				remaining[index] = false
				drainHistoryReclamation(t, s)
				for i, retained := range remaining {
					if !retained {
						continue
					}
					segments, err := historySegments(t.Context(), s.db, chats[i].ID, 0)
					if err != nil || len(segments) != i+1 {
						t.Fatal("restorable history lost", i, segments, err)
					}
				}
				if removed, err := s.ChatTombstoned(t.Context(), entry.ChatID); err != nil || !removed {
					t.Fatal(removed, err)
				}
				if _, err := s.CreateChat(t.Context(), Chat{ID: entry.ChatID, Workspace: chats[index].Workspace}); !errors.Is(err, ErrChatFinalized) {
					t.Fatal("finalized identity revived", err)
				}
			}
			var count int
			if err := s.db.QueryRow("SELECT count(*) FROM chats").Scan(&count); err != nil || count != 0 {
				t.Fatal("last owner leaked retained metadata", count, err)
			}
		})
	}
}

func TestRecycleFinalizationResumesAfterBoundedMetadataCleanup(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	chat := chats[2]
	now := time.Now().UTC()
	entry, err := s.BeginRecycle(t.Context(), chat.ID, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AdvanceRecycle(t.Context(), chat.ID, entry.Token, "retaining", "retained", now); err != nil {
		t.Fatal(err)
	}
	if err = s.BeginRecycleFinalization(t.Context(), chat.ID, entry.Token, RecycleExpiry, now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	recordInventedNativeResults(t, s, entry)
	done, err := s.FinalizeRecycleBatch(t.Context(), chat.ID, entry.Token)
	if err != nil || done {
		t.Fatal("expected resumable cleanup batch", done, err)
	}
	root := s.root
	s.Close()
	s, err = Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	entryAfter, err := s.RecycleEntry(t.Context(), chat.ID)
	if err != nil || entryAfter.Phase != "erasing" {
		t.Fatal(entryAfter, err)
	}
	finishRecycleMetadata(t, s, entry)
	if head, err := s.RecipientHead(t.Context(), chats[0].ID); err != nil || head != chats[1].ID {
		t.Fatal("active ancestor not promoted", head, err)
	}
	drainHistoryReclamation(t, s)
	if _, err = s.Chat(t.Context(), chat.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if done, err = s.FinalizeRecycleBatch(t.Context(), chat.ID, entry.Token); err != nil || !done {
		t.Fatal("completed finalization retry failed", done, err)
	}
}

func TestRecycleExpiryCanRecoverInterruptedRestore(t *testing.T) {
	s, chat, _, _, _ := workspaceFixture(t)
	now := time.Now().UTC()
	entry, err := s.BeginRecycle(t.Context(), chat.ID, chat.Generation, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, transition := range [][2]string{{"retaining", "retained"}, {"retained", "restoring"}} {
		if err = s.AdvanceRecycle(t.Context(), chat.ID, entry.Token, transition[0], transition[1], now); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.BeginRecycleFinalization(t.Context(), chat.ID, entry.Token, RecycleExpiry, now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("unexpired restore was finalized", err)
	}
	if err = s.BeginRecycleFinalization(t.Context(), chat.ID, entry.Token, RecycleExpiry, now.Add(30*24*time.Hour)); err != nil {
		t.Fatal("expired interrupted restore stuck", err)
	}
	if err = s.PublishRecycleRestore(t.Context(), chat.ID, entry.Token, now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("restore bypassed expiry reservation", err)
	}
}
