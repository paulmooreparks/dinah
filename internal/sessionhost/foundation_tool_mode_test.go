package sessionhost

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFoundationToolCaptureRetainsSnapshotPolicyAndHeaderBoundary(t *testing.T) {
	s, capture, store := foundationReplyFixture(t)
	s.identity.Provider = "codex"
	p := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&p)
	capture.RecordPrompt(s, &p)
	for _, part := range []struct{ kind, status, mode string }{{"tool_call", "pending", "snapshot"}, {"tool_call_update", "in_progress", "append"}, {"tool_call_update", "completed", "snapshot"}} {
		raw, _ := json.Marshal(map[string]any{"sessionUpdate": part.kind, "toolCallId": "invented-call", "title": "Invented title", "status": part.status, "content": []any{map[string]any{"type": "content", "content": map[string]string{"type": "text", "text": "Invented output"}}}})
		if err := capture.host.Foundation.update(s, raw, func(text string) string { return text }); err != nil {
			t.Fatal(err)
		}
		page, err := store.ReadMessages(t.Context(), s.ID(), 0, 64)
		if err != nil {
			t.Fatal(err)
		}
		last := page.Messages[len(page.Messages)-1]
		var meta struct {
			Kind   string `json:"updateKind"`
			Mode   string `json:"toolMode"`
			Header int64  `json:"headerBytes"`
			ID     string `json:"toolId"`
		}
		if err = json.Unmarshal(last.Metadata, &meta); err != nil {
			t.Fatal(err)
		}
		body, err := store.ReadText(t.Context(), last.MessageKey, "text", 0)
		if err != nil {
			t.Fatal(err)
		}
		if meta.Kind != part.kind || meta.Mode != part.mode || meta.ID != "invented-call" || meta.Header < 0 || meta.Header > int64(len(body.Text)) || body.Text[meta.Header:] != "Invented output" {
			t.Fatal(meta, body)
		}
	}
	oversized := strings.Repeat("invented-id", 2000)
	raw, _ := json.Marshal(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": oversized, "status": "completed"})
	if err := capture.host.Foundation.update(s, raw, func(text string) string { return text }); err != nil {
		t.Fatal("oversized identity broke raw capture", err)
	}
	page, err := store.ReadMessages(t.Context(), s.ID(), 0, 64)
	if err != nil {
		t.Fatal(err)
	}
	last := page.Messages[len(page.Messages)-1]
	identity, err := store.ReadText(t.Context(), last.MessageKey, "tool_id", 0)
	if err != nil || identity.Text != oversized {
		t.Fatal("raw typed identity was truncated", err)
	}
}
