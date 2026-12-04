package foundation

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestRecycleReservationRetainsHistoryAndSurvivesReopen(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	now := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	entry, err := s.BeginRecycle(t.Context(), chats[2].ID, 1, now)
	if err != nil || entry.Phase != "retaining" || entry.ExpiresAt-entry.RemovedAt != int64(30*24*time.Hour) {
		t.Fatal(entry, err)
	}
	again, err := s.BeginRecycle(t.Context(), chats[2].ID, 1, now.Add(time.Hour))
	if err != nil || again != entry {
		t.Fatal("duplicate removal changed reservation", again, err)
	}
	if _, err = s.Chat(t.Context(), chats[2].ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("reserved chat remained visible", err)
	}
	if _, err = s.RecipientHead(t.Context(), chats[0].ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("recycling promoted an ancestor", err)
	}
	if err = s.DeleteChat(t.Context(), chats[2].ID, 1); !errors.Is(err, ErrChatRecycled) {
		t.Fatal("final erase bypassed reservation", err)
	}
	// Final deletion of the visible ancestors cannot release the bin's ownership.
	for _, chat := range chats[:2] {
		if err = s.DeleteChat(t.Context(), chat.ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	drainHistoryReclamation(t, s)
	var references, messages, attachments int
	if err = s.db.QueryRow("SELECT count(*) FROM chat_history_owners WHERE owner_chat=?", chats[2].ID).Scan(&references); err != nil || references != 2 {
		t.Fatal(references, err)
	}
	if err = s.db.QueryRow("SELECT count(*) FROM messages").Scan(&messages); err != nil || messages != 3 {
		t.Fatal(messages, err)
	}
	if err = s.db.QueryRow("SELECT count(*) FROM provider_sessions").Scan(&attachments); err != nil || attachments != 3 {
		t.Fatal(attachments, err)
	}
	root := s.root
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	entries, err := s.ListRecycleEntries(t.Context(), "", 1)
	if err != nil || len(entries) != 1 || entries[0] != entry {
		t.Fatal(entries, err)
	}
	for _, source := range chats {
		demand, e := s.ProjectionDemand(t.Context(), source.ID)
		if e != nil || demand.Eligible {
			t.Fatal("bin created active projection demand", demand, e)
		}
	}
	for _, transition := range [][2]string{{"retaining", "retained"}, {"retained", "restoring"}, {"restoring", "restored_cleanup"}} {
		if err = s.AdvanceRecycle(t.Context(), entry.ChatID, entry.Token, transition[0], transition[1], now); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.PublishRecycleRestore(t.Context(), entry.ChatID, entry.Token, now); err != nil {
		t.Fatal(err)
	}
	segments, err := s.HistorySegments(t.Context(), entry.ChatID, 0)
	if err != nil || len(segments) != 3 {
		t.Fatal(segments, err)
	}
	for _, source := range chats {
		demand, e := s.ProjectionDemand(t.Context(), source.ID)
		if e != nil || !demand.Eligible || demand.Through != 1 {
			t.Fatal("restore failed to renew inherited demand", demand, e)
		}
	}
	if err = s.PublishRecycleRestore(t.Context(), entry.ChatID, entry.Token, now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("stale restore accepted", err)
	}
}

func TestRecyclePlainChatBlocksPhysicalLifecycleAndStaleActions(t *testing.T) {
	s, chat, _, _, _ := workspaceFixture(t)
	now := time.Date(2026, 12, 3, 8, 0, 0, 123456789, time.UTC)
	entry, err := s.BeginRecycle(t.Context(), chat.ID, chat.Generation, now)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	err = s.DeleteChatWithLifecycle(t.Context(), chat.ID, chat.Generation, false, func(context.Context) error { called = true; return nil })
	if !errors.Is(err, ErrChatRecycled) || called {
		t.Fatal("physical lifecycle bypassed bin", err, called)
	}
	for _, transition := range [][2]string{{"retaining", "retained"}, {"retained", "restoring"}, {"restoring", "restored_cleanup"}} {
		if err = s.AdvanceRecycle(t.Context(), entry.ChatID, entry.Token, transition[0], transition[1], now); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.PublishRecycleRestore(t.Context(), entry.ChatID, entry.Token, now.Add(30*24*time.Hour-time.Nanosecond)); err != nil {
		t.Fatal("restore refused before exact expiry", err)
	}
	restored, err := s.Chat(t.Context(), chat.ID)
	if err != nil || restored.Generation != chat.Generation+1 {
		t.Fatal(restored, err)
	}
	if _, err = s.BeginRecycle(t.Context(), chat.ID, chat.Generation, now); !errors.Is(err, ErrSwitchChanged) {
		t.Fatal("stale pre-restore request accepted", err)
	}
	newEntry, err := s.BeginRecycle(t.Context(), chat.ID, restored.Generation, now)
	if err != nil || newEntry.Token == entry.Token {
		t.Fatal(newEntry, err)
	}
	if err = s.AdvanceRecycle(t.Context(), entry.ChatID, entry.Token, "retaining", "retained", now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal("old token mutated new reservation", err)
	}
}

func TestRecycleAncestorSelfRetentionAndExpiryBoundary(t *testing.T) {
	s, chats, _, _ := historyChainFixture(t)
	now := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	entry, err := s.BeginRecycle(t.Context(), chats[0].ID, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AdvanceRecycle(t.Context(), entry.ChatID, "stale", "retaining", "retained", now); !errors.Is(err, ErrRecycleChanged) {
		t.Fatal(err)
	}
	if err = s.AdvanceRecycle(t.Context(), entry.ChatID, entry.Token, "retaining", "retained", now); err != nil {
		t.Fatal(err)
	}
	if err = s.AdvanceRecycle(t.Context(), entry.ChatID, entry.Token, "retained", "restoring", now.Add(30*24*time.Hour)); !errors.Is(err, ErrRecycleExpired) {
		t.Fatal("restore accepted at expiry", err)
	}
	// Removing descendants leaves the recycled source's implicit self ownership.
	for i := 2; i > 0; i-- {
		if err = s.DeleteChat(t.Context(), chats[i].ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	drainHistoryReclamation(t, s)
	var deleting, pending bool
	if err = s.db.QueryRow("SELECT deleting,reclaim_pending FROM chats WHERE id=?", entry.ChatID).Scan(&deleting, &pending); err != nil || deleting || pending {
		t.Fatal("bin source reclaimed", deleting, pending, err)
	}
	for _, transition := range [][2]string{{"retained", "restoring"}, {"restoring", "restored_cleanup"}} {
		if err = s.AdvanceRecycle(t.Context(), entry.ChatID, entry.Token, transition[0], transition[1], now); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.PublishRecycleRestore(t.Context(), entry.ChatID, entry.Token, now); err != nil {
		t.Fatal(err)
	}
	if head, e := s.RecipientHead(t.Context(), entry.ChatID); e != nil || head != entry.ChatID {
		t.Fatal("explicit restore did not reclaim dormant recipient", head, e)
	}
}
