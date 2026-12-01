package sessionhost

import (
	"encoding/json"
	"fmt"
	"testing"

	"studio/internal/acp"
)

func replayLookupFixture(groups int) (*History, []json.RawMessage, int) {
	saved := &Transcript{SessionID: "fixture", Provider: "codex"}
	replay := &Transcript{SessionID: "fixture", Provider: "codex", Messages: make([]ConversationMessage, groups, groups+4)}
	for i := range groups {
		saved.Messages = append(saved.Messages, ConversationMessage{Role: deliveredRole, Text: "notice", Delivered: &DeliveredMessage{Prompt: fmt.Sprintf("fixture prompt %d", i)}}, ConversationMessage{Role: "agent", Text: "reply"})
		replay.Messages[i] = ConversationMessage{Role: "agent", Text: "reply", TurnID: "turn", ItemID: fmt.Sprint(i)}
	}
	replay.Messages = append(replay.Messages, ConversationMessage{Role: "you", Text: "held"})
	h := &History{saved: saved, replay: replay}
	h.RecordIdentifiedMessageLocked(true, "fixture", acp.MessageIdentity{TurnID: "turn", ItemID: "0", ContentMode: "snapshot"}, "reply", func(s string) string { return s })
	raw, _ := json.Marshal(map[string]any{"content": map[string]string{"type": "text", "text": fmt.Sprintf("fixture prompt %d", groups-1)}})
	return h, []json.RawMessage{raw}, groups
}

func BenchmarkReplayDeliveryLookup(b *testing.B) {
	for _, groups := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprint(groups), func(b *testing.B) {
			h, held, start := replayLookupFixture(groups)
			identity := acp.MessageIdentity{TurnID: "turn", ItemID: "0", ContentMode: "snapshot"}
			visible := func(s string) string { return s }
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				h.RestoreDeliveryLocked("fixture", held, start)
				h.RecordIdentifiedMessageLocked(true, "fixture", identity, "reply", visible)
			}
		})
	}
}
