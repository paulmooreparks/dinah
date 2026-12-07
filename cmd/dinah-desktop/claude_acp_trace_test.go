package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestClaudeACPTraceLaunchOptIn(t *testing.T) {
	isolateWorkspaceSettings(t)
	a := &App{}
	t.Cleanup(a.closeAgentLogs)
	key := product.EnvPrefix + "CLAUDE_ACP_TRACE"
	for _, value := range []string{"", "0", "true", "unexpected"} {
		t.Setenv(key, value)
		if a.claudeACPTrace() != nil || a.agentLogs.trace != nil {
			t.Fatal("disabled diagnostic initialized trace", value)
		}
	}
	t.Setenv(key, "1")
	writer := a.claudeACPTrace()
	if writer == nil || writer != a.logs().trace {
		t.Fatal("enabled diagnostic did not select existing rotating writer")
	}
	if _, err := writer.Write([]byte("invented diagnostic trace\n")); err != nil {
		t.Fatal(err)
	}
	if err := a.logs().trace.Flush(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(acpTracePath())
	if err != nil || string(data) != "invented diagnostic trace\n" {
		t.Fatal("diagnostic trace destination mismatch", err)
	}
	t.Setenv(key, "")
	if a.claudeACPTrace() != nil {
		t.Fatal("later disabled launch retained trace selection")
	}
}

// The settings key claudeProtocolTrace turns the Claude trace on as well, read
// when a Claude connection starts, so it needs no launch environment. Absent or
// false leaves the launch opt-in as the only switch.
func TestClaudeACPTraceSettingsKey(t *testing.T) {
	isolateWorkspaceSettings(t)
	a := &App{}
	t.Cleanup(a.closeAgentLogs)
	t.Setenv(product.EnvPrefix+"CLAUDE_ACP_TRACE", "")
	if a.claudeACPTrace() != nil {
		t.Fatal("trace on with neither switch")
	}
	a.mu.Lock()
	a.settings.ClaudeProtocolTrace = true
	a.mu.Unlock()
	if w := a.claudeACPTrace(); w == nil || w != a.logs().trace {
		t.Fatal("the settings key did not turn the trace on")
	}
	a.mu.Lock()
	a.settings.ClaudeProtocolTrace = false
	a.mu.Unlock()
	if a.claudeACPTrace() != nil {
		t.Fatal("the trace stayed on after the key was turned off")
	}
	var s Settings
	if err := json.Unmarshal([]byte(`{"claudeProtocolTrace":true}`), &s); err != nil || !s.ClaudeProtocolTrace {
		t.Fatalf("the settings file key is not read: %v", err)
	}
}
