package claudeagent

import (
	"encoding/json"
	"strings"
	"testing"

	"studio/internal/acp"
)

// A judgement's instructions go through ACP's documented systemPrompt, in
// place of Claude Code's where the adapter advertises override, and never
// through the adapter's undocumented _meta systemPrompt option.
func TestABareSessionsInstructionsUseTheDocumentedSystemPrompt(t *testing.T) {
	meta, _ := json.Marshal(BareMeta())
	if strings.Contains(string(meta), "systemPrompt") {
		t.Errorf("the bare session's _meta still has a system prompt: %s", meta)
	}
	var caps acp.AgentCapabilities
	_ = json.Unmarshal([]byte(`{"sessionCapabilities":{"systemPrompt":{"mode":{"override":{}}}}}`), &caps)
	if p := BareSystemPrompt(caps); p == nil || p.Mode != "override" || p.Content[0].Text != bareInstructions {
		t.Errorf("with override advertised: %+v", p)
	}
	var appendOnly acp.AgentCapabilities
	_ = json.Unmarshal([]byte(`{"sessionCapabilities":{"systemPrompt":{}}}`), &appendOnly)
	if p := BareSystemPrompt(appendOnly); p == nil || p.Mode != "append" {
		t.Errorf("with append only: %+v", p)
	}
	if p := BareSystemPrompt(acp.AgentCapabilities{}); p != nil {
		t.Errorf("with nothing advertised: %+v", p)
	}
}
