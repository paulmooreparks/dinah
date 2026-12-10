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
	if err := a.SetInstructionsForEveryTeamLead("  Brief each chat before assigning work.  "); err != nil {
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
	const leadHeading = "[Instructions from the person for every team lead]\nBrief each chat before assigning work."
	if got := a.standingInstructions(member); !order(got, "[Instructions from the person for every chat]\nAnswer in British English.",
		"[Instructions for your team]\nPost results in the team group.", "[Instructions for your team]\nAsk the lead before changing a shared file.",
		"[Your role in your team]\nReview every change to the parser.") || strings.Contains(got, "[Instructions from the person for every team lead]") || strings.Contains(got, "Brief each chat before assigning work.") {
		t.Errorf("the non-lead chat's layers are out of order or included team-lead instructions:\n%s", got)
	}
	if got := a.standingInstructions(lead); !order(got, "[Instructions from the person for every chat]\nAnswer in British English.",
		leadHeading,
		"[Instructions for your team]\nPost results in the team group.", "[Instructions for your team]\nAsk the lead before changing a shared file.",
		"[Your role in your team]\nLead the parser work.") {
		t.Errorf("the lead lost its team-lead, team, or role layer:\n%s", got)
	}
	if got := a.standingInstructions(director); !order(got, "[Instructions from the person for every chat]\nAnswer in British English.",
		leadHeading,
		"[Instructions for your team]\nPost results in the team group.") || strings.Contains(got, "Ask the lead before") {
		t.Errorf("the director got a lower team's instructions or lost its team-lead layer:\n%s", got)
	}
	if err := a.SetInstructionsForEveryChat(strings.Repeat("x", 8001)); err == nil {
		t.Error("instructions over 8,000 characters were taken")
	}
	if err := a.SetInstructionsForEveryTeamLead(strings.Repeat("x", 8001)); err == nil {
		t.Error("team-lead instructions over 8,000 characters were taken")
	}
	if err := a.SetTeamInstructions("not-a-known-chat", "Anything."); err == nil {
		t.Error("instructions were set for a lead the bus does not know")
	}

	const memberChat = "codex:member"
	if err := a.updateSettings(func(s *Settings) error {
		if s.BusSessions == nil {
			s.BusSessions = map[string]string{}
		}
		s.BusSessions[memberChat] = member
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	gotRole, err := a.RoleInstructions(memberChat)
	if err != nil || gotRole != "Review every change to the parser." {
		t.Fatalf("RoleInstructions = %q, %v", gotRole, err)
	}
	if err := a.SetRoleInstructions(memberChat, "  Review parser and lexer changes.  "); err != nil {
		t.Fatal(err)
	}
	if gotRole, err := a.RoleInstructions(memberChat); err != nil || gotRole != "Review parser and lexer changes." {
		t.Fatalf("updated RoleInstructions = %q, %v", gotRole, err)
	}
	if got := a.standingInstructions(member); !strings.Contains(got, "[Your role in your team]\nReview parser and lexer changes.") {
		t.Errorf("standingInstructions missed updated role instructions:\n%s", got)
	}
	if err := a.SetRoleInstructions(memberChat, "   "); err != nil {
		t.Fatal(err)
	}
	if gotRole, err := a.RoleInstructions(memberChat); err != nil || gotRole != "" {
		t.Fatalf("cleared RoleInstructions = %q, %v", gotRole, err)
	}
	if got := a.standingInstructions(member); strings.Contains(got, "[Your role in your team]") {
		t.Errorf("standingInstructions kept cleared role section:\n%s", got)
	}
	if err := a.SetRoleInstructions(memberChat, strings.Repeat("x", 8001)); err == nil {
		t.Error("role instructions over 8,000 characters were taken")
	}
	if err := a.SetRoleInstructions("not-a-known-chat", "Anything."); err == nil {
		t.Error("role instructions were set for a chat the bus does not know")
	}
}
