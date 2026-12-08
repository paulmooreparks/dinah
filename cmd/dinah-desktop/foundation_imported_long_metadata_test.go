package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"studio/internal/foundation"
	"studio/internal/foundation/importfixture"
	"studio/internal/sessionhost"
)

func TestImportedLongMetadataReadChatDisplayMatchesSmallMetadata(t *testing.T) {
	importfixture.Use(t)
	for _, complete := range []bool{true, false} {
		name := "complete"
		if !complete {
			name = "incomplete"
		}
		t.Run(name, func(t *testing.T) {
			ctx, root, ws := t.Context(), t.TempDir(), t.TempDir()
			if err := foundation.InitFresh(ctx, root); err != nil {
				t.Fatal(err)
			}
			store, err := foundation.Open(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { store.Close() })

			prefix := fmt.Sprintf(`{"complete":%v,"sessionId":"native-long","provider":"devin","summary":"`, complete)
			const suffix = `"}`
			longMeta := []byte(prefix + strings.Repeat("s", foundation.ChunkBytes+1-len(prefix)-len(suffix)) + suffix)
			if len(longMeta) != foundation.ChunkBytes+1 {
				t.Fatalf("len(longMeta) = %d, want %d", len(longMeta), foundation.ChunkBytes+1)
			}
			smallMeta := []byte(fmt.Sprintf(`{"complete":%v,"sessionId":"native-small","provider":"devin","summary":"short"}`, complete))

			makeChat := func(id, nativeID string) foundation.OfflineChat {
				sessionID := id + "-attachment"
				return foundation.OfflineChat{
					Chat:                foundation.Chat{ID: id, Workspace: ws, Title: "Imported " + id, Provider: "devin", ActiveSessionID: sessionID, Generation: 1, Head: true},
					TranscriptWorkspace: ws,
					Attachments:         []foundation.OfflineAttachment{{Session: foundation.ProviderSession{ID: sessionID, ChatID: id, Provider: "devin", NativeID: nativeID}}},
					MessageCount:        2,
					ReadMessages: func(_ context.Context, emit func(foundation.OfflineMessage) error) error {
						if err := emit(foundation.OfflineMessage{Seq: 1, Complete: true, Input: foundation.MessageInput{ChatID: id, SessionID: sessionID, EventID: id + "-1", Role: "you", Kind: "text", Text: strings.NewReader("hello"), Metadata: []byte(`{"legacy":{"index":0}}`)}}); err != nil {
							return err
						}
						return emit(foundation.OfflineMessage{Seq: 2, Complete: true, Input: foundation.MessageInput{ChatID: id, SessionID: sessionID, EventID: id + "-2", Role: "agent", Kind: "text", Text: strings.NewReader("reply"), Metadata: []byte(`{"legacy":{"index":1}}`)}})
					},
				}
			}

			smallChat := makeChat("small-chat", "native-small")
			smallChat.LegacyMetadata = smallMeta
			longChat := makeChat("long-chat", "native-long")
			longChat.LegacyMetadataReader = func(context.Context) (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(longMeta)), nil
			}

			plan := foundation.OfflineImportPlan{
				ID:         "long-metadata-display-" + name,
				CapturedAt: time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC),
				Chats:      []foundation.OfflineChat{smallChat, longChat},
			}
			if _, err := store.ImportOffline(ctx, plan, func(context.Context) (func(), error) { return func() {}, nil }); err != nil {
				t.Fatal(err)
			}
			stop, err := store.StartDisplayProjection(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(stop)
			for _, id := range []string{"small-chat", "long-chat"} {
				if err := store.RefreshDisplayOwner(ctx, id); err != nil {
					t.Fatal(err)
				}
				deadline := time.Now().Add(5 * time.Second)
				for {
					page, err := store.ReadDisplayHistory(ctx, id, "", 64)
					if err != nil {
						t.Fatal(err)
					}
					if !page.Backfilling {
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("display backfill timed out for %s", id)
					}
					time.Sleep(10 * time.Millisecond)
				}
			}

			a := &App{foundation: store}
			t.Cleanup(a.closeChatStates)
			for _, id := range []string{"small-chat", "long-chat"} {
				s := newSessionState(&sessionSeed{ID: id})
				a.runtime.PutConversationLocked(id, s)
				sessionhost.AppendChat(s, sessionhost.EventUpdate, map[string]any{"sessionId": id, "update": map[string]string{"sessionUpdate": "foundation_changed"}})
			}

			smallView, err := a.ReadChatDisplay("small-chat")
			if err != nil {
				t.Fatal(err)
			}
			longView, err := a.ReadChatDisplay("long-chat")
			if err != nil {
				t.Fatal(err)
			}

			if longView.Complete != smallView.Complete || longView.Complete != complete {
				t.Fatalf("Complete long=%v, small=%v, want %v", longView.Complete, smallView.Complete, complete)
			}
			if longView.Warning != smallView.Warning {
				t.Fatalf("Warning long=%q, small=%q", longView.Warning, smallView.Warning)
			}
			if (longView.StreamGen != "") != complete || (longView.StreamThrough != 0) != complete {
				t.Fatalf("long stream fence = (%q, %d), want non-empty=%v", longView.StreamGen, longView.StreamThrough, complete)
			}
			if (smallView.StreamGen != "") != complete || (smallView.StreamThrough != 0) != complete {
				t.Fatalf("small stream fence = (%q, %d), want non-empty=%v", smallView.StreamGen, smallView.StreamThrough, complete)
			}
			if len(longView.Messages) != len(smallView.Messages) || len(longView.Messages) != 2 {
				t.Fatalf("messages len long=%d, small=%d, want 2", len(longView.Messages), len(smallView.Messages))
			}
		})
	}
}
