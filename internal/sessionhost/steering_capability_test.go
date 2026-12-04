package sessionhost

import (
	"context"
	"testing"

	"studio/internal/acp"
)

type unadvertisedSteerer struct{ *lifecycleConnection }

func (*unadvertisedSteerer) CanSteer(string) bool { return false }
func (*unadvertisedSteerer) Steer(context.Context, acp.PromptParams, func()) error {
	return acp.ErrSteeringRejected
}

func TestReachedHooksRemainUsableWhenNativeSteeringIsNotAdvertised(t *testing.T) {
	io, _ := turnFixture()
	c := NewConversation(Identity{ID: "chat", Provider: "claude"}, InitialActivity{Open: true, Working: true}, false, false)
	c.JoinBus("fixture")
	io.host.LookupConversation = func(string) *Conversation { return c }
	io.host.SessionConnection = func(*Conversation) Connection { return &unadvertisedSteerer{&lifecycleConnection{}} }
	io.host.HooksReach = func(string) (bool, error) { return true, nil }
	if !io.CanSteer(c.ID(), nil) {
		t.Fatal("absent native capability hid reached hooks")
	}
	if io.CanSteer(c.ID(), []Attachment{{Name: "fixture.png", Kind: "file", MimeType: "image/png"}}) {
		t.Fatal("text hooks accepted an image")
	}
	io.host.HooksReach = func(string) (bool, error) { return false, nil }
	if io.CanSteer(c.ID(), nil) {
		t.Fatal("unreached hooks offered steering")
	}
}

type identitySteerer struct {
	*lifecycleConnection
	native   string
	images   bool
	received string
}

func (c *identitySteerer) CanSteer(id string) bool { return id == c.native }
func (c *identitySteerer) CanSteerContent(id string, types []string) bool {
	if id != c.native {
		return false
	}
	for _, kind := range types {
		if kind == "image" && !c.images {
			return false
		}
	}
	return true
}
func (c *identitySteerer) Steer(_ context.Context, p acp.PromptParams, delivered func()) error {
	c.received = p.SessionID
	delivered()
	return nil
}

func TestSteeringCapabilityUsesCurrentNativeAttachment(t *testing.T) {
	io, _ := turnFixture()
	c := NewConversation(Identity{ID: "chat-stable", NativeID: "codex:old", Provider: "codex"}, InitialActivity{Open: true, Working: true}, false, false)
	conn := &identitySteerer{lifecycleConnection: &lifecycleConnection{}, native: "codex:old"}
	io.host.LookupConversation = func(id string) *Conversation {
		if id == c.ID() {
			return c
		}
		return nil
	}
	io.host.SessionConnection = func(*Conversation) Connection { return conn }
	if !io.CanSteer(c.ID(), nil) {
		t.Fatal("initial native attachment did not offer steering")
	}
	conn.native = "codex:current"
	c.ActivateNativeAttachment(NativeAttachment{NativeID: conn.native, Provider: "codex", Generation: 2})
	if !io.CanSteer(c.ID(), nil) {
		t.Error("loaded current Codex attachment did not offer text steering")
	}
	if !io.CanSteer(c.ID(), []Attachment{{Name: "fixture.txt", Kind: "file", MimeType: "text/plain"}}) {
		t.Error("supported attachment lost native identity")
	}
	if io.CanSteer(c.ID(), []Attachment{{Name: "fixture.png", Kind: "file", MimeType: "image/png"}}) {
		t.Error("text model offered image steering")
	}
	conn.images = true
	if !io.CanSteer(c.ID(), []Attachment{{Name: "fixture.png", Kind: "file", MimeType: "image/png"}}) {
		t.Error("image-capable model lost native identity")
	}
	io.host.SaveSteering = func(s *Conversation, _ string, _ *DocRef, _ []Attachment, _ Prompt) (int64, error) {
		if s.ID() != "chat-stable" {
			t.Error("ledger lost stable chat identity")
		}
		return 9, nil
	}
	io.host.Remember = func(string, string, string, string, *DocRef) {}
	p := NewPrompt("Invented steering guidance", nil)
	gate := c.BeginSubmission()
	if err := io.SubmitSteer(c, gate, p, p.Text(), nil, nil); err != nil {
		t.Error(err)
	}
	gate.Release()
	if conn.received != "codex:current" {
		t.Errorf("submission ID = %q, want current native attachment", conn.received)
	}
	conn.native = "codex:unloaded"
	if io.CanSteer(c.ID(), nil) {
		t.Error("unloaded attachment offered steering")
	}
	if io.CanSteer("missing", nil) {
		t.Error("missing chat offered steering")
	}
}
