package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"

	"studio/internal/acp"
	"studio/internal/sessionhost"
)

func reopenPNG(t *testing.T) acp.ContentBlock {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	return acp.ContentBlock{Type: "image", MimeType: "image/png", Data: base64.StdEncoding.EncodeToString(encoded.Bytes())}
}

// Exercise the host's actual load/resume and session/update dispatch with a
// controlled ACP peer. No native provider process or credential is involved.
func TestSavedPictureProtocolReopen(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		resume, partial, omitEntireImage bool
	}{
		{name: "resume", resume: true},
		{name: "load-image-without-bytes"},
		{name: "load-no-image-events", omitEntireImage: true},
		{name: "partial-load-omits-image", resume: true, partial: true, omitEntireImage: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, c := providerTestApp(t)
			initial := acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}
			if tc.resume {
				initial.AgentCapabilities.SessionCapabilities.Resume = &struct{}{}
			}
			a.runtime.PutProviderLocked("codex", newTestProvider(c, initial))
			ws := t.TempDir()
			const id = "codex:reopen-fixture"
			img := reopenPNG(t)
			prompt := sessionhost.ConversationMessage{Role: "you", Text: "Inspect these two identical pictures.", Images: []acp.ContentBlock{img, img}, Provider: "codex", SessionID: id}
			answer := sessionhost.ConversationMessage{Role: "agent", Text: "Both are visible.", Provider: "codex", SessionID: id}
			seed := &sessionhost.Transcript{SessionID: id, Provider: "codex", Workspace: ws, Complete: !tc.partial, Messages: []sessionhost.ConversationMessage{prompt}}
			if !tc.partial {
				seed.Messages = append(seed.Messages, answer)
			}
			if err := sessionhost.WriteTranscript(configDir(), seed); err != nil {
				t.Fatal(err)
			}
			update := func(kind string, content acp.ContentBlock) {
				data, err := json.Marshal(map[string]any{"sessionUpdate": kind, "content": content})
				if err != nil {
					t.Fatal(err)
				}
				notify(a, id, string(data))
			}
			c.onLoad = func() {
				update("user_message_chunk", acp.ContentBlock{Type: "text", Text: prompt.Text})
				if !tc.omitEntireImage {
					update("user_message_chunk", acp.ContentBlock{Type: "image"})
					update("user_message_chunk", acp.ContentBlock{Type: "image"})
				}
				update("agent_message_chunk", acp.ContentBlock{Type: "text", Text: answer.Text})
			}
			info, err := a.OpenSessionAt(ws, id)
			if err != nil {
				t.Fatal(err)
			}
			wantResume := tc.resume && !tc.partial
			if info.Resumed != wantResume || (countCalls(c, "session/resume") == 1) != wantResume || (countCalls(c, "session/load") == 1) == wantResume {
				t.Fatalf("wrong protocol route: resumed=%v loads=%d resumes=%d", info.Resumed, countCalls(c, "session/load"), countCalls(c, "session/resume"))
			}
			kept := readSaved(t, id)
			view := a.SavedConversation(id)
			for _, got := range [][]sessionhost.ConversationMessage{kept.Messages, view.Messages} {
				if len(got) != 2 || got[0].Text != prompt.Text || got[1].Text != answer.Text || !reflect.DeepEqual(got[0].Images, prompt.Images) {
					var images int
					if len(got) > 0 {
						images = len(got[0].Images)
					}
					t.Fatalf("reopen changed transcript: rows=%d, image occurrences on prompt=%d, want 2", len(got), images)
				}
			}
		})
	}
}

func TestSavedPictureDeletedTombstoneStaysClosed(t *testing.T) {
	a, c := providerTestApp(t)
	a.runtime.PutProviderLocked("codex", newTestProvider(c, acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
	ws := t.TempDir()
	const id = "codex:gone"
	seed := &sessionhost.Transcript{SessionID: id, Provider: "codex", Workspace: ws, Complete: true, Deleted: true}
	if err := sessionhost.WriteTranscript(configDir(), seed); err != nil {
		t.Fatal(err)
	}
	a.settings.RemovedChats = map[string]chatRemoval{id: {Stage: "deleted"}}
	if _, err := a.OpenSessionAt(ws, id); err == nil {
		t.Fatal("deleted chat reopened")
	}
	if countCalls(c, "session/load")+countCalls(c, "session/resume")+countCalls(c, "session/new") != 0 {
		t.Fatal("deleted chat reached the provider")
	}
	if got := readSaved(t, id); !reflect.DeepEqual(seed, got) {
		t.Fatal("deleted transcript changed")
	}
}
