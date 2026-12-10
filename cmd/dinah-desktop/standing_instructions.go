package main

import (
	"context"
	"errors"
	"strings"
	"sync"

	"studio/internal/acp"
	"studio/internal/bus"
	"studio/internal/communication"
)

// A chat's standing instructions (docs/design/layered-instructions.md) are
// given to its agent once per session instead of with every turn: Dinah's
// own text, then the person's layers. They go in the session's systemPrompt
// when the agent advertises ACP's capability for it (Claude's adapter, and
// Dinah's own adapters for Codex, which passes them on as Codex's documented
// developer_instructions, and for Ollama), and otherwise with the session's
// first prompt. A change reaches a chat when its session next starts.

// standingHeading begins the standing text, so that the window leaves it out
// of the transcript when it goes with a prompt (continuation.go). It takes the
// product's name from the profile.
var standingHeading = "[" + product.Name + " Standing Instructions]\n"

// standingLayerLimit is the most a layer may hold, as Paul decided on 9
// December 2026.
const standingLayerLimit = 8000

type standingLayer struct{ title, text string }

// standingInstructions is the standing text for a session of the chat with
// the bus identity busID.
func (a *App) standingInstructions(busID string) string {
	var b strings.Builder
	b.WriteString(standingHeading)
	b.WriteString(a.appletStanding())
	b.WriteString(communication.Window(a.agentPerson()))
	if layers := a.personLayers(busID); len(layers) > 0 {
		b.WriteString("\n\nThe sections below come from the person. Where one conflicts with the rules above about the bus and applets, those rules still hold.")
		for _, layer := range layers {
			b.WriteString("\n\n[" + layer.title + "]\n" + layer.text)
		}
	}
	return b.String()
}

// personLayers are the person's layers for a chat, in order, each trimmed
// and at most standingLayerLimit characters; empty layers are left out.
func (a *App) personLayers(busID string) []standingLayer {
	var out []standingLayer
	add := func(title, text string) {
		if text = limitLayer(text); text != "" {
			out = append(out, standingLayer{title, text})
		}
	}
	a.mu.Lock()
	everyChat := a.settings.InstructionsForEveryChat
	everyTeamLead := a.settings.InstructionsForEveryTeamLead
	a.mu.Unlock()
	add("Instructions from the person for every chat", everyChat)
	if busID == "" {
		return out
	}
	var isLead bool
	var remit string
	var teams []string
	_, _ = a.busHost().IfOpen(func(b *bus.Bus) error {
		ctx := context.Background()
		isLead, _ = b.IsLead(ctx, busID)
		remit, _ = b.Remit(ctx, busID)
		teams = teamInstructionsChain(ctx, b, busID)
		return nil
	})
	if isLead {
		add("Instructions from the person for every team lead", everyTeamLead)
	}
	for _, text := range teams {
		add("Instructions for your team", text)
	}
	add("Your role in your team", remit)
	return out
}

// teamInstructionsChain is the instructions of every team the chat belongs
// to, outermost first, as Paul decided on 9 December 2026: the team it leads,
// the team its lead leads, and so on up. A team without instructions is
// left out. The walk stops at a chat already seen, should the bus ever hold
// a cycle.
func teamInstructionsChain(ctx context.Context, b *bus.Bus, chat string) []string {
	var leads []string
	seen := map[string]bool{}
	if lead, _ := b.IsLead(ctx, chat); lead {
		leads = append(leads, chat)
	}
	seen[chat] = true
	for cur := chat; ; {
		lead, _, err := b.LeadOf(ctx, cur)
		if err != nil || lead == "" || seen[lead] {
			break
		}
		seen[lead] = true
		leads = append(leads, lead)
		cur = lead
	}
	var out []string
	for i := len(leads) - 1; i >= 0; i-- {
		if text, err := b.TeamInstructions(ctx, leads[i]); err == nil && text != "" {
			out = append(out, text)
		}
	}
	return out
}

// SetInstructionsForEveryChat sets the person's standing text for every
// chat, which each chat receives when its session next starts.
func (a *App) SetInstructionsForEveryChat(text string) error {
	return a.setStandingSetting("instructions for every chat", text, func(s *Settings, v string) {
		s.InstructionsForEveryChat = v
	})
}

// SetInstructionsForEveryTeamLead sets the person's standing text for every
// chat that leads a team, which each lead receives when its session next starts.
func (a *App) SetInstructionsForEveryTeamLead(text string) error {
	return a.setStandingSetting("instructions for every team lead", text, func(s *Settings, v string) {
		s.InstructionsForEveryTeamLead = v
	})
}

func (a *App) setStandingSetting(label, text string, assign func(*Settings, string)) error {
	text = strings.TrimSpace(text)
	if len([]rune(text)) > standingLayerLimit {
		return errors.New(label + " can be at most 8,000 characters")
	}
	if err := a.updateSettings(func(s *Settings) error {
		assign(s, text)
		return nil
	}); err != nil {
		return err
	}
	a.emitSettingsChanged()
	return nil
}

// TeamInstructions are the instructions for the team the chat leadChat leads.
func (a *App) TeamInstructions(leadChat string) (string, error) {
	lead := a.knownBusID(leadChat)
	if lead == "" {
		return "", errors.New("the lead must be a chat that " + product.Name + " knows on the bus")
	}
	var text string
	err := a.busHost().With(func(b *bus.Bus) error {
		var err error
		text, err = b.TeamInstructions(context.Background(), lead)
		return err
	})
	return text, err
}

// SetTeamInstructions sets the instructions for the team the chat leadChat
// leads; each chat in the team, and in the teams below it, receives them
// when its session next starts.
func (a *App) SetTeamInstructions(leadChat, text string) error {
	lead := a.knownBusID(leadChat)
	if lead == "" {
		return errors.New("the lead must be a chat that " + product.Name + " knows on the bus")
	}
	return a.busHost().With(func(b *bus.Bus) error { return b.SetTeamInstructions(context.Background(), lead, text) })
}

// RoleInstructions are the role instructions for chat, or "".
func (a *App) RoleInstructions(chat string) (string, error) {
	busID := a.knownBusID(chat)
	if busID == "" {
		return "", errors.New("the chat must be a chat that " + product.Name + " knows on the bus")
	}
	var text string
	err := a.busHost().With(func(b *bus.Bus) error {
		var err error
		text, err = b.Remit(context.Background(), busID)
		return err
	})
	return text, err
}

// SetRoleInstructions sets or clears the role instructions for chat; the chat
// receives the change when its session next starts.
func (a *App) SetRoleInstructions(chat, text string) error {
	busID := a.knownBusID(chat)
	if busID == "" {
		return errors.New("the chat must be a chat that " + product.Name + " knows on the bus")
	}
	text = strings.TrimSpace(text)
	if len([]rune(text)) > standingLayerLimit {
		return errors.New("role instructions can be at most 8,000 characters")
	}
	return a.busHost().With(func(b *bus.Bus) error {
		ctx := context.Background()
		if text == "" {
			return b.ClearRoleRemit(ctx, busID)
		}
		return b.SetRoleRemit(ctx, busID, busID, text)
	})
}

func limitLayer(text string) string {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > standingLayerLimit {
		text = strings.TrimSpace(string(r[:standingLayerLimit]))
	}
	return text
}

// standingInSystemPrompt says the provider's agent takes the standing text
// in its session's systemPrompt, as it advertises at initialize.
func (a *App) standingInSystemPrompt(provider string) bool {
	a.mu.Lock()
	_, init := a.providerInitLocked(provider)
	a.mu.Unlock()
	return init.AgentCapabilities.SystemPromptAppend()
}

// standingSystemPrompt is the systemPrompt of a session request, or nil for
// an agent that does not advertise one, whose standing text goes with the
// session's first prompt instead (standingForTurn).
func (a *App) standingSystemPrompt(provider, busID string) *acp.SystemPrompt {
	if !a.standingInSystemPrompt(provider) {
		return nil
	}
	return acp.AppendedSystemPrompt(a.standingInstructions(busID))
}

// standingSent records, by chat, the native session its standing text went
// to with a prompt, so that it goes once per session.
type standingSent struct {
	mu   sync.Mutex
	sent map[string]string
}

// standingForTurn is the standing text to send with a chat's prompt: all of
// it with the first prompt of a session whose agent took no systemPrompt,
// and nothing otherwise.
func (a *App) standingForTurn(s *Session) string {
	if s == nil || a.standingInSystemPrompt(s.Provider()) {
		return ""
	}
	native := s.NativeID()
	a.standingFirst.mu.Lock()
	defer a.standingFirst.mu.Unlock()
	if a.standingFirst.sent == nil {
		a.standingFirst.sent = map[string]string{}
	}
	if a.standingFirst.sent[s.ID()] == native {
		return ""
	}
	a.standingFirst.sent[s.ID()] = native
	return a.standingInstructions(s.BusID())
}

// forgetStandingSent makes a chat's next prompt carry its standing text again
// when its agent takes no systemPrompt, as after its session is reopened.
func (a *App) forgetStandingSent(chat string) {
	a.standingFirst.mu.Lock()
	delete(a.standingFirst.sent, chat)
	a.standingFirst.mu.Unlock()
}
