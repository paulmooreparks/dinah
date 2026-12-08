package main

import (
	"encoding/json"
	"testing"
	"time"

	"studio/internal/foundation"
)

func TestFoundationRecycleDraftSurvivesStagingAndRejectsFinalizedStaleSave(t *testing.T) {
	a, _ := providerTestApp(t)
	root := t.TempDir()
	if err := foundation.InitFresh(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.foundation = store
	chat, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: t.TempDir(), Title: "Invented cleanup draft"})
	if err != nil {
		t.Fatal(err)
	}
	draftKey := "dinah-draft:chat:" + chat.ID
	state := UIState{Version: 1, Values: map[string]json.RawMessage{
		draftKey:                     json.RawMessage(`"invented composer draft"`),
		"dinah-draft:chat:unrelated": json.RawMessage(`"unrelated composer"`),
		"document-draft:invented":    json.RawMessage(`"document content"`),
		"window-layout":              json.RawMessage(`{"x":12}`),
	}}
	assertDraft := func(present bool) {
		t.Helper()
		saved, e := a.ReadUIState()
		if e != nil || (saved.Values[draftKey] != nil) != present || compactJSON(saved.Values["document-draft:invented"]) != `"document content"` || compactJSON(saved.Values["dinah-draft:chat:unrelated"]) != `"unrelated composer"` || compactJSON(saved.Values["window-layout"]) != `{"x":12}` {
			t.Fatal(saved, e, present)
		}
	}
	if err = a.SaveUIState(state); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	entry, err := store.BeginRecycle(t.Context(), chat.ID, chat.Generation, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.SaveUIState(state); err != nil {
		t.Fatal(err)
	}
	assertDraft(true)
	if err = store.AdvanceRecycle(t.Context(), chat.ID, entry.Token, "retaining", "retained", now); err != nil {
		t.Fatal(err)
	}
	if err = store.BeginRecycleFinalization(t.Context(), chat.ID, entry.Token, foundation.RecycleDeleteNow, now); err != nil {
		t.Fatal(err)
	}
	if err = a.SaveUIState(state); err != nil {
		t.Fatal(err)
	}
	assertDraft(false)
	if done, e := store.FinalizeRecycleBatch(t.Context(), chat.ID, entry.Token); e != nil || !done {
		t.Fatal(done, e)
	}
	if err = a.SaveUIStateChanges(UIStateChanges{Version: 1, Set: map[string]json.RawMessage{draftKey: json.RawMessage(`"late stale replacement"`)}}); err != nil {
		t.Fatal(err)
	}
	assertDraft(false)
	if state.Values[draftKey] == nil {
		t.Fatal("UI-state filtering mutated caller's retry snapshot")
	}
}

func TestFoundationCleanupListingUsesClosedMetadataAndSupportsRemoval(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	if err := foundation.InitFresh(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.foundation = store
	first, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: t.TempDir(), Title: "Earlier whole second", UpdatedAt: "2026-01-01T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.CreateChat(t.Context(), foundation.Chat{Workspace: t.TempDir(), Title: "Later fractional second", UpdatedAt: "2026-01-01T00:00:00.1Z"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(t.Context(), foundation.ProviderSession{ID: "invented-active-copy", ChatID: first.ID, Provider: "codex", NativeID: "invented-native"}); err != nil {
		t.Fatal(err)
	}
	entry, err := store.BeginRecycle(t.Context(), second.ID, second.Generation, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	listing, err := a.ListChatCleanup()
	if err != nil || len(listing.Rows) != 1 || len(listing.Removed) != 1 {
		t.Fatal(listing, err)
	}
	row, removed := listing.Rows[0], listing.Removed[0]
	if row.SessionID != first.ID || row.Provider != "codex" || len(row.ProgramCopies) != 1 || !row.MessageCountKnown || row.Open || !row.Eligible || row.Refusal != "" {
		t.Fatal(row)
	}
	if removed.SessionID != entry.ChatID || removed.RemovedAt == "" || removed.ExpiresAt == "" || removed.Restorable || removed.RestoreRefusal != "This entry is not ready for Restore." {
		t.Fatal(removed)
	}
	one, err := a.cleanupRowFor(first.ID)
	if err != nil || len(one.Rows) != 1 || len(one.Removed) != 0 {
		t.Fatal("single active lookup included unrelated bin entries", one, err)
	}
	one, err = a.cleanupRowFor(second.ID)
	if err != nil || len(one.Rows) != 0 || len(one.Removed) != 1 || one.Removed[0].SessionID != second.ID {
		t.Fatal(one, err)
	}
	// The provider fixture records every RPC; local inventory must make none.
	if len(conn.calls.Snapshot()) != 0 {
		t.Fatal("cleanup listing contacted a provider", conn.calls.Snapshot())
	}
	if err = store.AdvanceRecycle(t.Context(), second.ID, entry.Token, "retaining", "retained", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err = store.AdvanceRecycle(t.Context(), second.ID, entry.Token, "retained", "restoring", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err = store.AdvanceRecycle(t.Context(), second.ID, entry.Token, "restoring", "restored_cleanup", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err = store.PublishRecycleRestore(t.Context(), second.ID, entry.Token, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if listing, e := a.cleanupRowFor(second.ID); e != nil || len(listing.Removed) != 1 || !listing.Removed[0].Restorable {
		t.Fatal(listing, e)
	}
	if result := a.RestoreRemovedChat(second.ID); !result.OK {
		t.Fatal(result)
	}
	listing, err = a.ListChatCleanup()
	if err != nil || len(listing.Rows) != 2 || listing.Rows[0].SessionID != first.ID || listing.Rows[1].SessionID != second.ID {
		t.Fatal("fractional timestamp sort is wrong", listing, err)
	}
	if err = a.RemoveChat(first.ID); err != nil {
		t.Fatalf("RemoveChat(first) failed: %v", err)
	}
	listing, err = a.ListChatCleanup()
	if err != nil || len(listing.Rows) != 1 || listing.Rows[0].SessionID != second.ID || len(listing.Removed) != 1 || listing.Removed[0].SessionID != first.ID || !listing.Removed[0].Restorable {
		t.Fatalf("listing after RemoveChat(first) = %+v, %v", listing, err)
	}
}
