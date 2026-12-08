package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"studio/internal/foundation"
	"studio/internal/foundation/importfixture"
)

func TestImportedSingletonRestoreKeepsHistoryAvailability(t *testing.T) {
	importfixture.Use(t)
	for _, unavailable := range []bool{true, false} {
		name := "explicit-empty"
		if unavailable {
			name = "unavailable"
		}
		t.Run(name, func(t *testing.T) {
			a, conn := providerTestApp(t)
			ctx := t.Context()
			root, ws := t.TempDir(), t.TempDir()
			if err := foundation.InitFresh(ctx, root); err != nil {
				t.Fatal(err)
			}
			store, err := foundation.Open(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			a.foundation = store
			state, err := a.SetWorkspace(ws)
			if err != nil {
				t.Fatal(err)
			}
			wsID := state.WorkspaceRecords[0].ID
			now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
			a.chatCleanupHooks.Now = func() time.Time { return now }
			id := "invented-recycle-" + name
			pin := WorkspacePin{Kind: "chat", Session: id, Title: "Original pin"}
			pinJSON, _ := json.Marshal(pin)
			removed := now.Add(-time.Hour)
			chat := foundation.OfflineChat{Chat: foundation.Chat{ID: id, Title: "Saved listing", Workspace: ws, Provider: "devin", ActiveSessionID: "attachment", Generation: 1, Head: true, HistoryUnavailable: unavailable}, Attachments: []foundation.OfflineAttachment{{Session: foundation.ProviderSession{ID: "attachment", ChatID: id, Provider: "devin", NativeID: id}}}, Recycle: &foundation.OfflineRecycle{RemovedAt: removed, ExpiresAt: removed.Add(30 * 24 * time.Hour), Phase: "retained", PinsKnown: true, Pins: []foundation.RecyclePin{{WorkspaceID: wsID, Position: 0, Value: pinJSON}}}}
			if !unavailable {
				chat.TranscriptWorkspace = ws
				chat.LegacyMetadata = []byte(`{"complete":true}`)
				chat.ReadMessages = func(context.Context, func(foundation.OfflineMessage) error) error { return nil }
			}
			if _, err = store.ImportOffline(ctx, foundation.OfflineImportPlan{ID: "invented-recycle-restore", CapturedAt: now, Chats: []foundation.OfflineChat{chat}}, func(context.Context) (func(), error) { return func() {}, nil }); err != nil {
				t.Fatal(err)
			}
			before := len(conn.calls.Snapshot())
			// Exercise the actual host operation with the composed display hook,
			// not a stub or an artificial direct lifecycle transition.
			listing, err := a.ListChatCleanup()
			if err != nil || len(listing.Removed) != 1 || !listing.Removed[0].Restorable || listing.Removed[0].MessageCountKnown == unavailable {
				t.Fatal(listing, err)
			}
			if result := a.RestoreRemovedChat(id); !result.OK || result.Row == nil || result.Row.Restorable || result.Row.Open || result.Row.MessageCountKnown == unavailable {
				t.Fatal(result)
			}
			if a.session(id) != nil || len(conn.calls.Snapshot()) != before {
				t.Fatal("restore started a provider")
			}
			gotPins := a.State().WorkspaceRecords[0].Pins
			if len(gotPins) != 1 || gotPins[0].Session != id || gotPins[0].Title != "Original pin" {
				t.Fatalf("restored pins: %+v", gotPins)
			}
			if err = store.Close(); err != nil {
				t.Fatal(err)
			}
			store, err = foundation.Open(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			a.foundation = store
			view, err := a.ReadChatDisplay(id)
			if err != nil || view.HistoryUnavailable != unavailable || view.Complete == unavailable || view.Backfilling || len(view.Messages) != 0 || (view.Warning != "") != unavailable {
				t.Fatalf("display: %+v %v", view, err)
			}
			list, err := a.ListChatCleanup()
			if err != nil || len(list.Rows) != 1 || list.Rows[0].SessionID != id || list.Rows[0].Title != "Saved listing" || list.Rows[0].MessageCountKnown == unavailable || !list.Rows[0].Pinned || len(list.Removed) != 0 {
				t.Fatalf("restored listing: %+v %v", list, err)
			}
		})
	}
}
