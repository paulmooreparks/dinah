package sessionhost

import (
	"encoding/json"
	"testing"
)

func TestFoundationNativeAppendAndCorrectionIdentity(t *testing.T) {
	s, capture, store := foundationReplyFixture(t)
	prompt := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&prompt)
	capture.RecordPrompt(s, &prompt)
	for _, update := range []struct{ item, mode, text string }{
		{"item-one", "append", "**Invented "},
		{"item-one", "append", "summary**"},
		{"item-two", "append", "Separate item"},
		{"item-one", "snapshot", "**Invented summary** with completion-only text"},
	} {
		raw, _ := json.Marshal(map[string]any{"sessionUpdate": "agent_thought_chunk", "turnId": "native-turn", "itemId": update.item, "contentMode": update.mode, "content": map[string]string{"type": "text", "text": update.text}})
		if err := capture.host.Foundation.update(s, raw, func(text string) string { return text }); err != nil {
			t.Fatal(err)
		}
	}
	page, err := store.ReadMessages(t.Context(), s.ID(), 0, 64)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Messages) != 4 {
		t.Fatalf("raw rows = %d, want prompt plus two native items and correction", len(page.Messages))
	}
	for i, want := range []struct{ item, operation, text string }{
		{"item-one", "append", "**Invented summary**"},
		{"item-two", "append", "Separate item"},
		{"item-one", "snapshot-correction", "**Invented summary** with completion-only text"},
	} {
		m := page.Messages[i+1]
		var meta map[string]any
		if err := json.Unmarshal(m.Metadata, &meta); err != nil {
			t.Fatal(err)
		}
		body, err := store.ReadText(t.Context(), m.MessageKey, "text", 0)
		if err != nil {
			t.Fatal(err)
		}
		if meta["nativeTurn"] != "native-turn" || meta["nativeItem"] != want.item || meta["operation"] != want.operation || body.Text != want.text {
			t.Fatalf("row %d identity/text mismatch: %s %q", i, m.Metadata, body.Text)
		}
	}
}
