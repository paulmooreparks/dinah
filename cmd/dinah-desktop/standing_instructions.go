package main

import (
	"context"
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
// of the transcript when it goes with a prompt (continuation.go).
const standingHeading = "[Dinah Standing Instructions]\n"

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
	if busID == "" {
		return out
	}
	var remit string
	_, _ = a.busHost().IfOpen(func(b *bus.Bus) error {
		remit, _ = b.Remit(context.Background(), busID)
		return nil
	})
	add("Your role in your team", remit)
	return out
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
