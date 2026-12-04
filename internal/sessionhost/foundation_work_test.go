package sessionhost

import "testing"

func TestFoundationWorkUsesActivePromptIdentity(t *testing.T) {
	s, _, _ := foundationReplyFixture(t)
	if s.FoundationWork().Active {
		t.Fatal("idle attachment claims an active turn")
	}
	p := foundationReplyPrompt(s, 1<<20)
	s.StartTurn(&p)
	work := s.FoundationWork()
	if !work.Active || work.ProviderSessionID != "provider-attachment" || work.HostTurn != "1" {
		t.Fatalf("active work = %+v", work)
	}
	s.mu.Lock()
	s.turns.promptActive = false
	s.mu.Unlock()
	if s.FoundationWork().Active {
		t.Fatal("remaining activity revives a completed prompt")
	}
}
