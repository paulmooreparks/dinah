package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"studio/internal/foundation"
)

func TestFoundationRecycleBinEndToEndLifecycle(t *testing.T) {
	t.Run("closed-stage-restore-and-final-delete", func(t *testing.T) {
		a, store, _ := openFoundationDeleteTestApp(t)
		ctx := context.Background()
		ws := t.TempDir()
		chat, err := store.CreateChat(ctx, foundation.Chat{Workspace: ws, Title: "Closed recycle chat"})
		if err != nil {
			t.Fatal(err)
		}
		if err = store.AttachSession(ctx, foundation.ProviderSession{ID: "att-closed", ChatID: chat.ID, Provider: "devin", NativeID: "native-closed"}); err != nil {
			t.Fatal(err)
		}
		deletedNative := ""
		a.chatCleanupHooks.DeleteProvider = func(_ context.Context, provider, nativeID string) (bool, error) {
			deletedNative = provider + ":" + nativeID
			return true, nil
		}

		listing, err := a.ListChatCleanup()
		if err != nil || len(listing.Rows) != 1 || !listing.Rows[0].Eligible || listing.Rows[0].Refusal != "" {
			t.Fatalf("closed listing = %+v, err=%v; want eligible row", listing, err)
		}

		if err = a.RemoveChat(chat.ID); err != nil {
			t.Fatalf("RemoveChat(closed): %v", err)
		}
		if _, err = store.Chat(ctx, chat.ID); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("Chat after RemoveChat = %v; want sql.ErrNoRows", err)
		}
		listing, err = a.ListChatCleanup()
		if err != nil || len(listing.Rows) != 0 || len(listing.Removed) != 1 || !listing.Removed[0].Restorable {
			t.Fatalf("recycled listing = %+v, err=%v", listing, err)
		}

		restored := a.RestoreRemovedChat(chat.ID)
		if !restored.OK {
			t.Fatalf("RestoreRemovedChat = %+v", restored)
		}
		if _, err = store.Chat(ctx, chat.ID); err != nil {
			t.Fatalf("Chat after RestoreRemovedChat = %v", err)
		}

		if err = a.RemoveChat(chat.ID); err != nil {
			t.Fatalf("second RemoveChat: %v", err)
		}
		final := a.DeleteRemovedChat(chat.ID)
		if !final.OK || final.Status != "deleted" || final.ProviderCopyRemains {
			t.Fatalf("DeleteRemovedChat = %+v", final)
		}
		if deletedNative != "devin:native-closed" {
			t.Fatalf("DeleteProvider saw %q, want devin:native-closed", deletedNative)
		}
		if ok, err := store.ChatTombstoned(ctx, chat.ID); err != nil || !ok {
			t.Fatalf("ChatTombstoned = %v, %v; want true", ok, err)
		}
	})

	t.Run("live-session-drain-and-empty-bin", func(t *testing.T) {
		a, store, _ := openFoundationDeleteTestApp(t)
		ctx := context.Background()
		info1, err := a.NewSessionAt(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		info2, err := a.NewSessionAt(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if a.session(info1.ID) == nil || a.session(info2.ID) == nil {
			t.Fatal("expected live sessions")
		}
		a.chatCleanupHooks.DeleteProvider = func(_ context.Context, _, _ string) (bool, error) {
			return true, nil
		}

		results := a.RemoveChats([]string{info1.ID, info2.ID})
		if len(results) != 2 || !results[0].OK || !results[1].OK {
			t.Fatalf("RemoveChats = %+v", results)
		}
		if a.session(info1.ID) != nil || a.session(info2.ID) != nil {
			t.Fatal("live sessions were not drained and detached")
		}

		emptied := a.EmptyChatRecycleBin()
		if len(emptied) != 2 || !emptied[0].OK || !emptied[1].OK {
			t.Fatalf("EmptyChatRecycleBin = %+v", emptied)
		}
		listing, err := a.ListChatCleanup()
		if err != nil || len(listing.Rows) != 0 || len(listing.Removed) != 0 {
			t.Fatalf("listing after EmptyChatRecycleBin = %+v, err=%v", listing, err)
		}
		for _, id := range []string{info1.ID, info2.ID} {
			if ok, err := store.ChatTombstoned(ctx, id); err != nil || !ok {
				t.Fatalf("ChatTombstoned(%q) = %v, %v; want true", id, ok, err)
			}
		}
	})

	t.Run("busy-and-switching-refusals-and-org-chart-delete", func(t *testing.T) {
		a, store, _ := openFoundationDeleteTestApp(t)
		ctx := context.Background()
		info, err := a.NewSessionAt(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		s := a.session(info.ID)
		if s == nil {
			t.Fatal("expected live session")
		}

		// Switching chat is ineligible in listing, RemoveChat, and OrgChartActions.
		s.SetSwitching(true)
		listing, err := a.ListChatCleanup()
		if err != nil || len(listing.Rows) != 1 || listing.Rows[0].Eligible || listing.Rows[0].Refusal == "" {
			t.Fatalf("switching listing = %+v, err=%v", listing, err)
		}
		err = a.RemoveChat(info.ID)
		var refused *chatCleanupRefusal
		if !errors.As(err, &refused) {
			t.Fatalf("RemoveChat while switching = %v; want refusal", err)
		}
		if a.session(info.ID) != s {
			t.Fatal("refused RemoveChat detached live session")
		}
		view, err := a.OrgChartActions(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		foundUnavailable := false
		for _, u := range view.Unavailable {
			if u.Kind == "delete_chat" && u.Reason != "" {
				foundUnavailable = true
			}
		}
		if !foundUnavailable {
			t.Fatalf("expected delete_chat unavailable while switching: %+v", view)
		}

		// Once idle, OrgChartActions offers delete_chat and ApplyOrgChartAction recycles it.
		s.SetSwitching(false)
		view, err = a.OrgChartActions(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		var deleteAction *OrgChartAction
		for i := range view.Actions {
			if view.Actions[i].Kind == "delete_chat" {
				deleteAction = &view.Actions[i]
				break
			}
		}
		if deleteAction == nil {
			t.Fatalf("expected delete_chat action for idle foundation chat: %+v", view)
		}
		forged, err := a.ApplyOrgChartAction(OrgChartActionRequest{Kind: "delete_chat", ChatID: info.ID, Token: "invented-forged-token"})
		if err != nil || forged.Status != "refused" {
			t.Fatalf("forged token = %+v, err=%v; want refused", forged, err)
		}
		applied, err := a.ApplyOrgChartAction(OrgChartActionRequest{Kind: "delete_chat", ChatID: info.ID, Token: deleteAction.Token})
		if err != nil || applied.Status != "succeeded" {
			t.Fatalf("ApplyOrgChartAction(delete_chat) = %+v, err=%v", applied, err)
		}
		if _, err = store.Chat(ctx, info.ID); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("chat still active after org chart delete: %v", err)
		}
		if entry, err := store.RecycleEntry(ctx, info.ID); err != nil || entry.Phase != "retained" {
			t.Fatalf("RecycleEntry = %+v, %v; want retained", entry, err)
		}
	})
}
