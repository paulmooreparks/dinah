package acp

import (
	"encoding/json"
	"strings"
	"testing"
)

// An agent's initialize answer says whether it takes a systemPrompt, and in
// which modes; a client sends one only as advertised.
func TestTheSystemPromptCapabilityIsReadAsAdvertised(t *testing.T) {
	for _, c := range []struct {
		json             string
		append, override bool
	}{
		{`{"sessionCapabilities":{}}`, false, false},
		{`{"sessionCapabilities":{"systemPrompt":{}}}`, true, false},
		{`{"sessionCapabilities":{"systemPrompt":{"mode":{"override":{}}}}}`, true, true},
	} {
		var caps AgentCapabilities
		if err := json.Unmarshal([]byte(c.json), &caps); err != nil {
			t.Fatal(err)
		}
		if caps.SystemPromptAppend() != c.append || caps.SystemPromptOverride() != c.override {
			t.Errorf("%s: append %t override %t", c.json, caps.SystemPromptAppend(), caps.SystemPromptOverride())
		}
	}
}

// An empty systemPrompt is never sent, and a session request without one
// leaves the field out.
func TestASystemPromptIsSentOnlyWithText(t *testing.T) {
	if AppendedSystemPrompt("") != nil || OverridingSystemPrompt("") != nil {
		t.Fatal("an empty systemPrompt was made")
	}
	plain, _ := json.Marshal(NewSessionParams{Cwd: "C:/Fixture", McpServers: []any{}})
	if strings.Contains(string(plain), "systemPrompt") {
		t.Errorf("a request without a system prompt sent %s", plain)
	}
	with, _ := json.Marshal(LoadSessionParams{SessionID: "s", Cwd: "C:/Fixture", McpServers: []any{}, SystemPrompt: AppendedSystemPrompt("Invented standing text.")})
	if !strings.Contains(string(with), `"systemPrompt":{"mode":"append","content":[{"type":"text","text":"Invented standing text."}]}`) {
		t.Errorf("the system prompt was sent as %s", with)
	}
}
