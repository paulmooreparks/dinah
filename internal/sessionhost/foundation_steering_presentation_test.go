package sessionhost

import (
	"encoding/json"
	"testing"
)

func TestFoundationSteeringDeliveryMetadata(t *testing.T) {
	for _, tc := range []struct {
		provider string
		late     bool
		state    string
	}{{"fixture", false, "delivered"}, {"codex", false, "accepted"}, {"codex", true, "sent"}} {
		t.Run(tc.state, func(t *testing.T) {
			s, capture, store := foundationReplyFixture(t)
			s.ActivateNativeAttachment(NativeAttachment{Provider: tc.provider, NativeID: s.NativeID(), ProviderSessionID: s.ProviderSessionID(), Generation: 1})
			p := NewPrompt("Invented steering input", nil).WithSteering(-9, 9)
			if tc.late {
				p = p.AsLateSteer(-9, 9)
			}
			capture.RecordPrompt(s, &p)
			page, err := store.ReadMessages(t.Context(), s.ID(), 0, 64)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Messages) != 1 {
				t.Fatalf("messages=%d", len(page.Messages))
			}
			var meta map[string]string
			if err = json.Unmarshal(page.Messages[0].Metadata, &meta); err != nil {
				t.Fatal(err)
			}
			if meta["steerId"] != "-9" || meta["steerState"] != tc.state {
				t.Fatalf("metadata=%v", meta)
			}
		})
	}
}
