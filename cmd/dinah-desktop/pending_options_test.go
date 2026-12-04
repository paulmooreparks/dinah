package main

import (
	"encoding/json"
	"testing"

	"studio/internal/acp"
	"studio/internal/codexagent"
	"studio/internal/sessionhost"
)

func TestPendingOptionsBridgeUsesCodexIdleAdapter(t *testing.T) {
	a := runtimeTestApp(t)
	s := sessionhost.NewConversation(sessionhost.Identity{ID: "invented-options-chat", Provider: "codex"}, sessionhost.InitialActivity{Open: true, Working: true}, false, false)
	conn := &codexagent.Conn{}
	release := s.WriteNativeAttachment()
	s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: "codex", NativeID: "codex:invented", Connection: conn})
	release()
	s.UpdateOptions([]acp.ConfigOption{{ID: "model", Name: "Model", Type: "select", CurrentValue: json.RawMessage(`"first"`), Options: json.RawMessage(`[{"value":"first"},{"value":"second"}]`)}})
	a.mu.Lock()
	a.runtime.PutConversationLocked(s.ID(), s)
	a.mu.Unlock()
	// No native session is loaded. Success proves the busy choice did not
	// call configure, which would otherwise refuse this invented session.
	options := sessionhost.NewOptions(sessionhost.OptionsHost{
		Conversation: a.session, Connection: func(*sessionhost.Conversation) sessionhost.Connection { return conn },
		Emit: func(string, any) {},
	})
	if _, err := options.Set(s.ID(), "model", json.RawMessage(`"second"`)); err != nil {
		t.Fatal(err)
	}
	if string(a.SessionPendingOptions(s.ID())["model"]) != `"second"` || string(a.SessionOptions(s.ID())[0].CurrentValue) != `"first"` {
		t.Fatal("bridge confused selected and active values")
	}
	if len(a.SessionPendingOptions("absent")) != 0 {
		t.Fatal("missing chat has pending choices")
	}
	state := a.SessionOptionState(s.ID())
	if state["stateGen"] == "" || state["stateVer"].(uint64) == 0 || string(state["pending"].(map[string]json.RawMessage)["model"]) != `"second"` || string(state["options"].([]acp.ConfigOption)[0].CurrentValue) != `"first"` {
		t.Fatal("combined getter lost active, pending or version")
	}
}
