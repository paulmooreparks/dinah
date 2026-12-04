package sessionhost

import (
	"strings"
	"testing"
)

func BenchmarkReplayCompletionCPU(b *testing.B) {
	saved := make([]ConversationMessage, 0, 6000)
	replay := make([]ConversationMessage, 0, 6000)
	for range 2000 {
		text := strings.Repeat("invented tool output ", 220)[:4096]
		saved = append(saved, ConversationMessage{Role: "you", Text: "invented prompt"}, ConversationMessage{Role: "tool", Text: text}, ConversationMessage{Role: "agent", Text: "invented reply"})
		replay = append(replay, ConversationMessage{Role: "you", Text: "invented prompt"}, ConversationMessage{Role: "tool", Text: strings.Clone(text)}, ConversationMessage{Role: "agent", Text: "invented reply"})
	}
	b.Run("LegacyFinish", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for range 2 {
				if _, ok := referenceReplayComparison(saved, replay); !ok {
					b.Fatal("reference mismatch")
				}
			}
		}
	})
	b.Run("StreamFinish", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if !ReplayRepresented(saved, replay) {
				b.Fatal("stream mismatch")
			}
		}
	})
	for i := range replay {
		if replay[i].Role == "tool" {
			replay[i].Text = strings.ReplaceAll(replay[i].Text, " ", "\t ")
		}
	}
	b.Run("LegacyWhitespace", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for range 2 {
				if _, ok := referenceReplayComparison(saved, replay); !ok {
					b.Fatal("reference mismatch")
				}
			}
		}
	})
	b.Run("StreamWhitespace", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if !ReplayRepresented(saved, replay) {
				b.Fatal("stream mismatch")
			}
		}
	})
}
