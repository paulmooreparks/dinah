package foundation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestImportedReplayRequiresOriginalPrefixAndAttachment(t *testing.T) {
	// "no-reader" has no product reader of the source format registered, so the
	// chat's history counts as incomplete and is never replayed.
	for _, scenario := range []string{"recover", "wrong-session", "complete", "partial-provider-history", "repeated-prompt", "concurrent-append", "generation", "missing-chunk", "missing-picture", "commit-failure", "no-reader"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			if scenario == "no-reader" {
				t.Cleanup(SetImportedSourceReaderForTest(nil))
			} else {
				useFixtureSourceReader(t)
			}
			s, root := offlineFixtureStore(t)
			c := offlineChat("chat", t.TempDir(), "", true, 1)
			c.LegacyMetadata = []byte(`{"complete":false,"sessionId":"native-chat","provider":"fixture"}`)
			if scenario == "complete" {
				c.LegacyMetadata = []byte(`{"complete":true,"sessionId":"native-chat","provider":"fixture"}`)
			}
			c.ReadMessages = func(_ context.Context, emit func(OfflineMessage) error) error {
				return emit(OfflineMessage{Seq: 1, Complete: true, Input: MessageInput{ChatID: "chat", SessionID: "chat-attachment", Role: "you", Kind: "text", EventID: "legacy-prompt", Text: strings.NewReader("first"), Metadata: []byte(`{"legacy":{"index":0}}`)}, Pictures: []OfflinePicture{{MediaType: "image/png", Reader: strings.NewReader("invented")}, {MediaType: "image/png", Reader: strings.NewReader("invented")}}})
			}
			if _, err := s.ImportOffline(ctx, OfflineImportPlan{ID: "fixture", CapturedAt: time.Now(), Chats: []OfflineChat{c}}, offlineExclude); err != nil {
				t.Fatal(err)
			}
			rows := []ReplayText{{"you", "first"}, {"agent", "answer"}, {"you", "next"}, {"agent", "second answer"}}
			native := "native-chat"
			if scenario == "wrong-session" {
				native = "another"
			}
			target, err := s.BeginImportedReplay(ctx, "chat", "chat-attachment", native, "fixture", 1)
			if err != nil {
				t.Fatal(err)
			}
			wantRows := 1
			switch scenario {
			case "partial-provider-history":
				rows = rows[2:]
			case "repeated-prompt":
				rows[2].Text = "first"
			case "concurrent-append":
				_, err = s.AppendMessage(ctx, MessageInput{ChatID: "chat", SessionID: "chat-attachment", EventID: "new", Role: "you", Text: strings.NewReader("live")})
				wantRows = 2
			case "generation":
				_, err = s.db.Exec("UPDATE chats SET generation=generation+1 WHERE id='chat'")
			case "missing-chunk":
				_, err = s.db.Exec("DELETE FROM message_text WHERE chat_id='chat'")
			case "missing-picture":
				p, e := s.Pictures(ctx, MessageKey{"chat", 1}, -1)
				if e != nil {
					t.Fatal(e)
				}
				err = os.Remove(filepath.Join(root, "pictures", p[0].Hash))
			case "commit-failure":
				_, err = s.db.Exec("CREATE TRIGGER abort_replay BEFORE INSERT ON messages WHEN NEW.seq=3 BEGIN SELECT RAISE(ABORT,'invented failure'); END")
			}
			if err != nil {
				t.Fatal(err)
			}
			committed, err := s.CompleteImportedReplay(ctx, target, rows)
			if scenario == "missing-picture" && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if scenario == "commit-failure" && err == nil {
				t.Fatal("expected write failure")
			}
			if scenario != "missing-picture" && scenario != "commit-failure" && err != nil {
				t.Fatal(err)
			}
			if committed != (scenario == "recover") {
				t.Fatalf("unexpected commit outcome: %v", committed)
			}
			if scenario == "recover" {
				wantRows = 4
				if committed, err := s.CompleteImportedReplay(ctx, target, rows); err != nil || committed {
					t.Fatal(err)
				}
			}
			var got int
			if err = s.db.QueryRow("SELECT COUNT(*) FROM messages WHERE chat_id='chat'").Scan(&got); err != nil || got != wantRows {
				t.Fatalf("rows %d, want %d: %v", got, wantRows, err)
			}
			partial, e := s.ImportedHistoryIncomplete(ctx, "chat")
			if e != nil || partial != (scenario != "complete" && scenario != "recover") {
				t.Fatalf("partial %v: %v", partial, e)
			}
		})
	}
}

func TestImportedChunkedMetadataMatchesSmallMetadata(t *testing.T) {
	useFixtureSourceReader(t)
	makeMetadata := func(complete *bool, targetBytes int) []byte {
		var prefix string
		if complete == nil {
			prefix = `{"sessionId":"native-chat","provider":"fixture","summary":"`
		} else {
			prefix = fmt.Sprintf(`{"complete":%v,"sessionId":"native-chat","provider":"fixture","summary":"`, *complete)
		}
		const suffix = `"}`
		padLen := targetBytes - len(prefix) - len(suffix)
		if padLen < 0 {
			t.Fatalf("targetBytes %d too small for prefix+suffix %d", targetBytes, len(prefix)+len(suffix))
		}
		meta := []byte(prefix + strings.Repeat("a", padLen) + suffix)
		if len(meta) != targetBytes {
			t.Fatalf("len(meta) = %d, want %d", len(meta), targetBytes)
		}
		return meta
	}

	boolPtr := func(v bool) *bool { return &v }
	for _, tc := range []struct {
		name      string
		complete  *bool
		malformed bool
		size      int
	}{
		{name: "complete-chunk-plus-one", complete: boolPtr(true), size: ChunkBytes + 1},
		{name: "complete-multi-chunk", complete: boolPtr(true), size: ChunkBytes*3 + 37},
		{name: "incomplete-chunk-plus-one", complete: boolPtr(false), size: ChunkBytes + 1},
		{name: "missing-complete-chunk-plus-one", complete: nil, size: ChunkBytes + 1},
		{name: "malformed-chunk-plus-one", malformed: true, size: ChunkBytes + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			var smallMeta, chunkedMeta []byte
			if tc.malformed {
				smallMeta = []byte(`{"complete":true,broken`)
				chunkedMeta = []byte(`{"complete":true,"summary":"` + strings.Repeat("x", tc.size))
			} else {
				smallMeta = makeMetadata(tc.complete, 128)
				chunkedMeta = makeMetadata(tc.complete, tc.size)
			}

			importOne := func(meta []byte, useReader bool) *Store {
				s, _ := offlineFixtureStore(t)
				c := offlineChat("chat", t.TempDir(), "", true, 1)
				if useReader {
					whole := meta
					c.LegacyMetadataReader = func(context.Context) (io.ReadCloser, error) {
						return io.NopCloser(bytes.NewReader(whole)), nil
					}
				} else {
					c.LegacyMetadata = meta
				}
				c.ReadMessages = func(_ context.Context, emit func(OfflineMessage) error) error {
					return emit(OfflineMessage{Seq: 1, Complete: true, Input: MessageInput{ChatID: "chat", SessionID: "chat-attachment", Role: "you", Kind: "text", EventID: "legacy-prompt", Text: strings.NewReader("first"), Metadata: []byte(`{"legacy":{"index":0}}`)}})
				}
				if _, err := s.ImportOffline(ctx, OfflineImportPlan{ID: "fixture", CapturedAt: time.Now(), Chats: []OfflineChat{c}}, offlineExclude); err != nil {
					t.Fatal(err)
				}
				return s
			}

			smallStore := importOne(smallMeta, false)
			chunkedStore := importOne(chunkedMeta, true)

			smallIncomplete, err := smallStore.ImportedHistoryIncomplete(ctx, "chat")
			if err != nil {
				t.Fatal(err)
			}
			chunkedIncomplete, err := chunkedStore.ImportedHistoryIncomplete(ctx, "chat")
			if err != nil {
				t.Fatal(err)
			}
			if chunkedIncomplete != smallIncomplete {
				t.Fatalf("ImportedHistoryIncomplete chunked=%v, small=%v", chunkedIncomplete, smallIncomplete)
			}

			smallReplay, err := smallStore.BeginImportedReplay(ctx, "chat", "chat-attachment", "native-chat", "fixture", 1)
			if err != nil {
				t.Fatal(err)
			}
			chunkedReplay, err := chunkedStore.BeginImportedReplay(ctx, "chat", "chat-attachment", "native-chat", "fixture", 1)
			if err != nil {
				t.Fatal(err)
			}
			if (chunkedReplay != nil) != (smallReplay != nil) {
				t.Fatalf("BeginImportedReplay eligibility chunked=%v, small=%v", chunkedReplay != nil, smallReplay != nil)
			}
			if chunkedReplay != nil {
				rows := []ReplayText{{"you", "first"}, {"agent", "recovered answer"}}
				smallCommitted, err := smallStore.CompleteImportedReplay(ctx, smallReplay, rows)
				if err != nil {
					t.Fatal(err)
				}
				chunkedCommitted, err := chunkedStore.CompleteImportedReplay(ctx, chunkedReplay, rows)
				if err != nil {
					t.Fatal(err)
				}
				if chunkedCommitted != smallCommitted || !chunkedCommitted {
					t.Fatalf("CompleteImportedReplay chunked=%v, small=%v", chunkedCommitted, smallCommitted)
				}
				afterIncomplete, err := chunkedStore.ImportedHistoryIncomplete(ctx, "chat")
				if err != nil || afterIncomplete {
					t.Fatalf("after replay ImportedHistoryIncomplete=%v, err=%v; want false", afterIncomplete, err)
				}
			}
		})
	}
}
