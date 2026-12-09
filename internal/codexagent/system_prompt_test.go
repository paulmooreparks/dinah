package codexagent

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"studio/internal/acp"
)

// A session's systemPrompt reaches Codex as its documented
// developer_instructions configuration key, and the adapter advertises that
// it takes one.
func TestASystemPromptBecomesDevelopersInstructions(t *testing.T) {
	var started []map[string]any
	c := fake(t, &testHandler{}, func(m message, send func(message)) {
		switch m.Method {
		case "initialize":
			send(answer(m, map[string]any{}))
		case "config/read":
			send(answer(m, map[string]any{"config": map[string]any{}}))
		case "thread/inject_items", "thread/unsubscribe":
			send(answer(m, map[string]any{}))
		case "model/list":
			send(answer(m, catalogResult()))
		case "thread/start":
			var p map[string]any
			json.Unmarshal(m.Params, &p)
			started = append(started, p)
			send(answer(m, map[string]any{"thread": map[string]string{"id": "thread"}, "model": "test", "reasoningEffort": "medium"}))
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var init acp.InitializeResult
	if err := c.Call(ctx, "initialize", acp.InitializeParams{ProtocolVersion: 1}, &init); err != nil {
		t.Fatal(err)
	}
	if !init.AgentCapabilities.SystemPromptAppend() || init.AgentCapabilities.SystemPromptOverride() {
		t.Fatal("the adapter does not advertise append mode alone")
	}
	var s acp.NewSessionResult
	params := SessionParams{LoadSessionParams: acp.LoadSessionParams{Cwd: "C:/test", McpServers: []any{}, SystemPrompt: acp.AppendedSystemPrompt("Invented standing text.")}}
	if err := c.Call(ctx, "session/new", params, &s); err != nil {
		t.Fatal(err)
	}
	if len(started) != 1 {
		t.Fatalf("%d threads were started", len(started))
	}
	if got := started[0]["config"].(map[string]any)["developer_instructions"]; got != "Invented standing text." {
		t.Fatalf("developer_instructions = %#v", got)
	}
}
