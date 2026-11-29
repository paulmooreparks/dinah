package sessionhost

import (
	"context"
	"strings"
	"testing"
)

func TestAskDeadlineTracksThisRequestRatherThanOtherWork(t *testing.T) {
	_, c := turnFixture()
	progress := &AskProgress{}
	p := c.WithReply(WithAskProgress(context.Background(), progress), NewPrompt("question", nil))
	c.Reserve(p)
	if got := progress.DeadlineText("Target"); !strings.HasPrefix(got, "Timeout:") {
		t.Fatal(got)
	}
	c.MarkDelivered(p)
	if got := progress.DeadlineText("Target"); !strings.Contains(got, "still working on this request") || strings.Contains(got, "Timeout") {
		t.Fatal(got)
	}
	p.Resolve(End{StopReason: "end_turn"})
	if got := progress.DeadlineText("Target"); !strings.Contains(got, "finished its turn") {
		t.Fatal(got)
	}
}

func TestAskAdmissionIsNotTurnStart(t *testing.T) {
	c := NewConversation(Identity{ID: "chat"}, InitialActivity{Open: true}, false, false)
	progress := &AskProgress{}
	p := c.WithReply(WithAskProgress(context.Background(), progress), NewPrompt("question", nil))
	c.AdmitReadyQuestion(p)
	if got := progress.DeadlineText("Target"); !strings.HasPrefix(got, "Timeout:") {
		t.Fatal(got)
	}
	c.StartTurn(&p)
	if got := progress.DeadlineText("Target"); !strings.Contains(got, "still working") {
		t.Fatal(got)
	}
}
