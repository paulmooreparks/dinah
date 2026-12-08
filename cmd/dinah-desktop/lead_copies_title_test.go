package main

import (
	"context"
	"strings"
	"testing"

	"studio/internal/bus"
	"studio/internal/sessionhost"
)

// The copy for a lead names the member by the name its chat has, whether the person gave it or Create did, and
// not as "a chat that reports to you".
func TestTheLeadCopyNamesTheMemberByItsChatName(t *testing.T) {
	a, _, member, leadBus, memberBus, _ := teamApp(t)
	if _, err := a.RenameSession(member.ID(), "Northstar Analyst"); err != nil {
		t.Fatal(err)
	}
	given := func(session string) {
		if err := a.busHost().With(func(b *bus.Bus) error {
			_, _, err := b.Deliver(context.Background(), session, "UserPromptSubmit")
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	given(memberBus)
	given(leadBus)
	a.copyToLead(member.ID(), "Check the corrected figures.", 2)
	if err := writeTranscript(&sessionhost.Transcript{SessionID: member.ID(), Provider: "codex", Workspace: member.Cwd(), Complete: true, Messages: []ConversationMessage{{Role: "you", Text: "Check the corrected figures."}, {Role: "agent", Text: "All four figures are right."}}}); err != nil {
		t.Fatal(err)
	}
	a.copyAnswerToLead(member)
	var texts []string
	group := ""
	if err := a.busHost().With(func(b *bus.Bus) error {
		var err error
		if group, err = b.TeamGroup(context.Background(), leadBus); err != nil {
			return err
		}
		msgs, err := b.RoomMessages(context.Background(), group, 50)
		for _, m := range msgs {
			if strings.HasPrefix(m.Text, "Copy for ") {
				texts = append(texts, m.Text)
			}
		}
		return err
	}); err != nil || len(texts) != 1 {
		t.Fatalf("copies: %v %v", texts, err)
	}
	if !strings.Contains(texts[0], "Northstar Analyst") || strings.Contains(texts[0], "reports to you") {
		t.Fatalf("the copy does not name the member: %q", texts[0])
	}
}
