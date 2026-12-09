package sessionhost

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Claude chat steered through its hooks with a picture gets the picture as
// a path to read, saved where the chat keeps its attachments, and the steer
// keeps the picture itself for the transcript and for the next prompt.
func TestAHookSteerCarriesAPictureAsAPathToRead(t *testing.T) {
	io, _ := turnFixture()
	c := NewConversation(Identity{ID: "chat", Provider: "claude"}, InitialActivity{Open: true, Working: true}, false, false)
	c.JoinBus("fixture")
	dir := t.TempDir()
	picture := []byte("\x89PNG\r\n\x1a\ninvented picture")
	var body string
	io.host.LookupConversation = func(string) *Conversation { return c }
	io.host.SessionConnection = func(*Conversation) Connection { return &unadvertisedSteerer{&lifecycleConnection{}} }
	io.host.HooksReach = func(string) (bool, error) { return true, nil }
	io.host.MakePrompt = func(_ *Conversation, text string, _ *DocRef, atts []Attachment) (Prompt, error) {
		return NewPrompt(text, nil), nil
	}
	io.host.SaveSteering = func(*Conversation, string, *DocRef, []Attachment, Prompt) (int64, error) { return 4, nil }
	io.host.QueueHookSteer = func(_ string, text string) (int64, error) { body = text; return 11, nil }
	io.host.Remember = func(string, string, string, string, *DocRef) {}
	io.host.SaveSteerFile = func(_ *Conversation, name string, data []byte) (string, error) {
		p := filepath.Join(dir, name)
		return p, os.WriteFile(p, data, 0o644)
	}
	atts := []Attachment{{Kind: "file", Name: "parser.png", MimeType: "image/png", Data: base64.StdEncoding.EncodeToString(picture)}}
	if !io.CanSteer(c.ID(), atts) {
		t.Fatal("a Claude chat with reached hooks did not offer steering with a picture")
	}
	if io.CanSteer(c.ID(), []Attachment{{Kind: "file", Name: "data.zip", MimeType: "application/zip", Data: base64.StdEncoding.EncodeToString([]byte("zip"))}}) {
		t.Error("a kind the agent's reading tool is not documented to read was offered as steering")
	}
	p := NewPrompt("Use the parser in this picture.", nil)
	gate := c.BeginSubmission()
	err := io.SubmitSteer(c, gate, p, p.Text(), nil, atts)
	gate.Release()
	if err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(dir, "parser.png")
	if got, err := os.ReadFile(saved); err != nil || !bytes.Equal(got, picture) {
		t.Fatalf("the picture was not kept for the agent: %v", err)
	}
	for _, want := range []string{"Use the parser in this picture.", "Read it with your file-reading tool before your next action", "- " + saved + " (picture)"} {
		if !strings.Contains(body, want) {
			t.Errorf("the steering text lacks %q:\n%s", want, body)
		}
	}
}

// Another agent's hooks carry text only, so a steer with a picture waits.
func TestAHookSteerCarriesFilesOnlyForAnAgentDocumentedToReadThem(t *testing.T) {
	io, _ := turnFixture()
	c := NewConversation(Identity{ID: "chat", Provider: "devin"}, InitialActivity{Open: true, Working: true}, false, false)
	c.JoinBus("fixture")
	io.host.LookupConversation = func(string) *Conversation { return c }
	io.host.SessionConnection = func(*Conversation) Connection { return &unadvertisedSteerer{&lifecycleConnection{}} }
	io.host.HooksReach = func(string) (bool, error) { return true, nil }
	io.host.SaveSteerFile = func(*Conversation, string, []byte) (string, error) { return "", nil }
	atts := []Attachment{{Kind: "file", Name: "parser.png", MimeType: "image/png", Data: base64.StdEncoding.EncodeToString([]byte("picture"))}}
	if io.CanSteer(c.ID(), atts) {
		t.Error("an agent not documented to read pictures was offered steering with one")
	}
}
