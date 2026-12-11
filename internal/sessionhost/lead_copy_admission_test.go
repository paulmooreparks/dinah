package sessionhost

import (
	"errors"
	"testing"
)

func TestPersonCopyPreparationPrecedesSteeringSubmissionGate(t *testing.T) {
	io, c := turnFixture()
	io.host.ResolveContinuation = func(id string) (string, error) { return id, nil }
	prepared := 0
	io.host.PrepareLeadCopy = func(s *Conversation, text string, n int) *LeadCopyIntent {
		prepared++
		submission := s.TrySubmission()
		if submission == nil {
			t.Fatal("copy preparation ran under submission gate")
		}
		submission.Release()
		return &LeadCopyIntent{Group: "invented team", Lead: "invented lead", Wrote: text}
	}
	stopped := errors.New("fixture stops before provider")
	io.host.MakePrompt = func(s *Conversation, _ string, _ *DocRef, _ []Attachment) (Prompt, error) {
		if gate := s.TrySubmission(); gate != nil {
			gate.Release()
			t.Fatal("steer construction did not retain existing submission gate")
		}
		return Prompt{}, stopped
	}
	if err := io.SteerActive(c.ID(), "prepare steer", nil, nil); !errors.Is(err, stopped) {
		t.Fatalf("steer result %v", err)
	}
	if prepared != 1 {
		t.Fatalf("preparation count %d", prepared)
	}
}
