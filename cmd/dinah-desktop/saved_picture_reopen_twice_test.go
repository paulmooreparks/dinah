package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"

	"studio/internal/acp"
	"studio/internal/sessionhost"
)

func TestSavedPictureReopenTwice(t *testing.T) {
	for _, partial := range []bool{false, true} {
		name := "complete"
		if partial {
			name = "partial"
		}
		t.Run(name, func(t *testing.T) {
			a, c := providerTestApp(t)
			a.runtime.PutProviderLocked("codex", newTestProvider(c, acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
			ws := t.TempDir()
			const id = "codex:reopen-twice"
			img := reopenPNG(t)
			original, err := base64.StdEncoding.DecodeString(img.Data)
			if err != nil {
				t.Fatal(err)
			}
			wantHash := sha256.Sum256(original)
			want := []sessionhost.ConversationMessage{
				{Role: "you", Text: "Inspect these two pictures.", Images: []acp.ContentBlock{img, img}, Provider: "codex", SessionID: id},
				{Role: "agent", Text: "Recovered answer.", Provider: "codex", SessionID: id},
				{Role: "you", Text: "Follow-up without pictures.", Provider: "codex", SessionID: id},
				{Role: "agent", Text: "Follow-up answer.", Provider: "codex", SessionID: id},
			}
			seed := &sessionhost.Transcript{SessionID: id, Provider: "codex", Workspace: ws, Complete: !partial, Messages: want}
			if partial {
				seed.Messages = want[:1]
			}
			if err := sessionhost.WriteTranscript(configDir(), seed); err != nil {
				t.Fatal(err)
			}
			c.onLoad = func() {
				for _, message := range want {
					kind := "user_message_chunk"
					if message.Role == "agent" {
						kind = "agent_message_chunk"
					}
					data, err := json.Marshal(map[string]any{"sessionUpdate": kind, "content": acp.ContentBlock{Type: "text", Text: message.Text}})
					if err != nil {
						t.Fatal(err)
					}
					notify(a, id, string(data))
				}
			}
			for open := 1; open <= 2; open++ {
				if open > 1 {
					closeChat(a, id)
				}
				info, err := a.OpenSessionAt(ws, id)
				if err != nil || info.Resumed || countCalls(c, "session/load") != open {
					t.Fatalf("open %d did not replay: %+v, %v", open, info, err)
				}
				kept := readSaved(t, id)
				if !kept.Complete {
					t.Fatalf("open %d left an incomplete transcript", open)
				}
				for _, got := range [][]sessionhost.ConversationMessage{kept.Messages, a.SavedConversation(id).Messages} {
					if len(got) != len(want) {
						t.Fatalf("open %d yielded %d rows, want %d", open, len(got), len(want))
					}
					for i, row := range got {
						if row.Role != want[i].Role || row.Text != want[i].Text || !reflect.DeepEqual(row.Images, want[i].Images) {
							t.Fatalf("open %d row %d changed role, text or picture count/order: got %d picture occurrences", open, i, len(row.Images))
						}
						for _, occurrence := range row.Images {
							decoded, err := base64.StdEncoding.DecodeString(occurrence.Data)
							if err != nil || sha256.Sum256(decoded) != wantHash {
								t.Fatalf("open %d row %d changed picture bytes", open, i)
							}
						}
					}
				}
			}
		})
	}
}
