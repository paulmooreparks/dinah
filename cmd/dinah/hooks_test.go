package main

import "testing"

func TestClaudeToolHookUsesCompleteCommandInput(t *testing.T) {
	config := HookConfig("C:/Programs With Spaces/dinah.exe")
	groups := config["PostToolUse"].([]any)
	hook := groups[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if hook["type"] != "command" || hook["command"] != "C:/Programs With Spaces/dinah.exe" {
		t.Fatalf("tool hook is not a direct command: %#v", hook)
	}
	args := hook["args"].([]any)
	if len(args) != 1 || args[0] != "hook" {
		t.Fatalf("tool hook arguments: %#v", args)
	}
	for _, event := range []string{"UserPromptSubmit", "Stop", "SubagentStart", "SubagentStop"} {
		groups := config[event].([]any)
		hook := groups[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
		if hook["type"] != "mcp_tool" {
			t.Fatalf("%s changed transport: %#v", event, hook)
		}
	}
}
