package codexagent

import (
	"context"
	"encoding/json"
	"studio/internal/acp"
	"testing"
)

type envelopeUpdateReceiver struct{ params json.RawMessage }

func (r *envelopeUpdateReceiver) Notify(_ string, params json.RawMessage) {
	r.params = append(json.RawMessage(nil), params...)
}
func (*envelopeUpdateReceiver) Request(context.Context, string, json.RawMessage) (any, *acp.Error) {
	return nil, nil
}

type directUpdateReceiver struct {
	envelopeUpdateReceiver
	id     string
	update json.RawMessage
}

func (r *directUpdateReceiver) NotifySessionUpdate(id string, update json.RawMessage) {
	r.id = id
	r.update = append(json.RawMessage(nil), update...)
}
func TestUpdateDirectReceiverAndWireFallback(t *testing.T) {
	update := map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": "invented <text>"}}
	wire := &envelopeUpdateReceiver{}
	direct := &directUpdateReceiver{}
	(&Conn{handler: wire}).update("chat", update)
	(&Conn{handler: direct}).update("chat", update)
	var envelope struct {
		SessionID string          `json:"sessionId"`
		Update    json.RawMessage `json:"update"`
	}
	if err := json.Unmarshal(wire.params, &envelope); err != nil {
		t.Fatal(err)
	}
	if direct.params != nil || direct.id != envelope.SessionID || string(direct.update) != string(envelope.Update) {
		t.Fatalf("direct differs: %s / %s", direct.update, envelope.Update)
	}
}
