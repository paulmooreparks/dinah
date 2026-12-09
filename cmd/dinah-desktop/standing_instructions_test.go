package main

import (
	"context"
	"strings"
	"testing"

	"studio/internal/acp"
	"studio/internal/bus"
	"studio/internal/codexagent"
	"studio/internal/communication"
)

// An agent that advertises ACP's systemPrompt receives the chat's standing
// instructions in its session request, on a new session and again on a
// reopened one, with the chat's role from its team; one that does not
// receives none there, since they go with its first prompt instead.
func TestStandingInstructionsGoInTheSystemPromptWhereAdvertised(t *testing.T) {
	a, _ := providerTestApp(t)
	ctx := context.Background()
	ws := t.TempDir()
	var member string
	err := a.busHost().With(func(b *bus.Bus) error {
		lead, err := b.RegisterSession(ctx, "window-lead", ws, "Invented Lead")
		if err != nil {
			return err
		}
		chat, err := b.RegisterSession(ctx, "window-member", ws, "Invented Reviewer")
		if err != nil {
			return err
		}
		member = chat.ID
		_, err = b.SetLeadWithRemit(ctx, chat.ID, lead.ID, "Review every change to the parser.")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	prompt := func(params any) *acp.SystemPrompt {
		if p, ok := params.(codexagent.SessionParams); ok {
			return p.SystemPrompt
		}
		t.Fatalf("unexpected parameters %T", params)
		return nil
	}
	if p := prompt(a.providerSessionParams("codex", "", ws, member, nil)); p != nil {
		t.Fatalf("an agent that advertises no systemPrompt was sent one: %+v", p)
	}
	conn := newTestProviderConnection()
	var init acp.InitializeResult
	init.AgentCapabilities.SessionCapabilities.SystemPrompt = &acp.SystemPromptCapability{}
	a.runtime.PutProviderLocked("codex", newTestProvider(conn, init))
	for _, native := range []string{"", "codex:reopened"} {
		p := prompt(a.providerSessionParams("codex", native, ws, member, nil))
		if p == nil || p.Mode != "append" || len(p.Content) != 1 {
			t.Fatalf("session %q got no appended system prompt: %+v", native, p)
		}
		text := p.Content[0].Text
		for _, want := range []string{standingHeading, communication.Window(a.agentPerson()), "[Your role in your team]\nReview every change to the parser."} {
			if !strings.Contains(text, want) {
				t.Errorf("session %q: the system prompt lacks %q", native, want)
			}
		}
	}
}
