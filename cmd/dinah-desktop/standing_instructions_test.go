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

// A chat's standing instructions hold the person's layers in order: every
// chat, then the instructions of every team it belongs to, outermost first,
// then its role. A lead's own team counts as one of its teams.
func TestStandingInstructionsLayerEveryChatTeamsAndRole(t *testing.T) {
	a, _ := providerTestApp(t)
	ctx := context.Background()
	ws := t.TempDir()
	if err := a.SetInstructionsForEveryChat("  Answer in British English.  "); err != nil {
		t.Fatal(err)
	}
	var director, lead, member string
	err := a.busHost().With(func(b *bus.Bus) error {
		for _, c := range []struct {
			name string
			id   *string
		}{{"window-director", &director}, {"window-lead", &lead}, {"window-member", &member}} {
			s, err := b.RegisterSession(ctx, c.name, ws, c.name)
			if err != nil {
				return err
			}
			*c.id = s.ID
		}
		if _, err := b.SetLeadWithRemit(ctx, lead, director, "Lead the parser work."); err != nil {
			return err
		}
		if _, err := b.SetLeadWithRemit(ctx, member, lead, "Review every change to the parser."); err != nil {
			return err
		}
		if err := b.SetTeamInstructions(ctx, director, "Post results in the team group."); err != nil {
			return err
		}
		return b.SetTeamInstructions(ctx, lead, "Ask the lead before changing a shared file.")
	})
	if err != nil {
		t.Fatal(err)
	}
	order := func(text string, parts ...string) bool {
		at := 0
		for _, p := range parts {
			i := strings.Index(text[at:], p)
			if i < 0 {
				return false
			}
			at += i + len(p)
		}
		return true
	}
	if got := a.standingInstructions(member); !order(got, "[Instructions from the person for every chat]\nAnswer in British English.",
		"[Instructions for your team]\nPost results in the team group.", "[Instructions for your team]\nAsk the lead before changing a shared file.",
		"[Your role in your team]\nReview every change to the parser.") {
		t.Errorf("the chat's layers are out of order or missing:\n%s", got)
	}
	if got := a.standingInstructions(lead); !order(got, "Post results in the team group.", "Ask the lead before changing a shared file.", "Lead the parser work.") {
		t.Errorf("the lead lost its own team's or its role's layer:\n%s", got)
	}
	if got := a.standingInstructions(director); strings.Contains(got, "Ask the lead before") || !strings.Contains(got, "Post results in the team group.") {
		t.Errorf("the director got a lower team's instructions or lost its own:\n%s", got)
	}
	if err := a.SetInstructionsForEveryChat(strings.Repeat("x", 8001)); err == nil {
		t.Error("instructions over 8,000 characters were taken")
	}
	if err := a.SetTeamInstructions("not-a-known-chat", "Anything."); err == nil {
		t.Error("instructions were set for a lead the bus does not know")
	}
}
