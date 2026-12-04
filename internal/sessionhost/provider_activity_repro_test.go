//go:build providerstatusprobe

package sessionhost

import (
	"slices"
	"testing"
)

// This diagnostic records notification-only behavior. It is not receiving for
// correct provider activity and does not establish a real provider's behavior.
func TestProviderActivityDiagnostic(t *testing.T) {
	updates := map[string]string{
		"thought":     `{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"Invented reasoning"}}`,
		"text":        `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Invented response"}}`,
		"tool":        `{"sessionUpdate":"tool_call","toolCallId":"invented","title":"Edit invented file","status":"in_progress"}`,
		"tool-update": `{"sessionUpdate":"tool_call_update","toolCallId":"invented","status":"in_progress"}`,
	}
	for name, update := range updates {
		t.Run(name, func(t *testing.T) {
			h, c, order := handlerFixture(t)
			notifyHandler(h, update)
			if !slices.Contains(*order, "agent:update") {
				t.Fatal("diagnostic failed to forward provider update")
			}
			if c.Working() || c.State().WorkActivity().Busy() {
				t.Fatal("source behavior changed; revisit diagnostic finding")
			}
			t.Log("Forwarded current-session provider activity while Working=false and WorkActivity.Busy=false")
			c.StartWork()
			notifyHandler(h, update)
			if !c.Working() {
				t.Fatal("active host claim lost on provider update")
			}
		})
	}
}
