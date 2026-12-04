package main

import (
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
