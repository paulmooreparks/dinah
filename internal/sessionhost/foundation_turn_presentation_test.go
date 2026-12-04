package sessionhost

import (
	"encoding/json"
	"strconv"
	"testing"
)

func TestFoundationTerminalPresentationIdentity(t *testing.T) {
	s, capture, store := foundationReplyFixture(t)
	s.mu.Lock()
	s.turns.generation = ^uint64(0) - 2
	s.mu.Unlock()
	for i := 0; i < 2; i++ {
		prompt := foundationReplyPrompt(s, 1<<20)
		s.StartTurn(&prompt)
		capture.RecordPrompt(s, &prompt)
		foundationReplyUpdate(t, s, capture, "Invented reply")
		original := map[string]any{"sessionId": s.ID(), "seconds": 0, "stopReason": "end_turn"}
		terminal := capture.CommitTurn(s, original)
		if _, exists := original["hostTurn"]; exists {
			t.Fatal("caller event map was modified")
		}
		var event map[string]any
		terminal.Emit(func(name string, value any) {
			if name != EventTurn {
				t.Fatalf("event = %s", name)
			}
			event = value.(map[string]any)
		})
		_, turn, _ := s.foundationReplyState()
		page, err := store.ReadMessages(t.Context(), s.ID(), 0, 64)
		if err != nil {
			t.Fatal(err)
		}
		var metadata struct {
			HostTurn uint64 `json:"hostTurn"`
		}
		if err := json.Unmarshal(page.Messages[len(page.Messages)-1].Metadata, &metadata); err != nil {
			t.Fatal(err)
		}
		if metadata.HostTurn != turn {
			t.Fatal("captured turn identity mismatch")
		}
		if event["hostTurn"] != strconv.FormatUint(turn, 10) {
			t.Fatal("terminal/page identity mismatch", event)
		}
		if event["providerSessionId"] != "provider-attachment" || event["seconds"] != 0 || event["stopReason"] != "end_turn" {
			t.Fatal("terminal facts changed", event)
		}
	}
}

func TestFoundationTerminalIdentitySurvivesNextTurnBeforeEmission(t *testing.T) {
	s, capture, _ := foundationReplyFixture(t)
	first := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&first)
	capture.RecordPrompt(s, &first)
	foundationReplyUpdate(t, s, capture, "First invented response")
	terminal := capture.CommitTurn(s, map[string]any{"sessionId": s.ID(), "seconds": 7, "stopReason": "end_turn"})
	second := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&second)
	capture.RecordPrompt(s, &second)
	foundationReplyUpdate(t, s, capture, "Second invented response")
	_, current, _ := s.foundationReplyState()
	if current != 2 {
		t.Fatal("fixture did not advance to the next turn")
	}
	terminal.Emit(func(name string, value any) {
		event := value.(map[string]any)
		if name != EventTurn || event["hostTurn"] != "1" || event["providerSessionId"] != "provider-attachment" || event["seconds"] != 7 {
			t.Fatal("delayed terminal rebound to mutable current state", event)
		}
	})
}
