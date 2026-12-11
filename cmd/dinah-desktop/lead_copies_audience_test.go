package main

import (
	"context"
	"strings"
	"testing"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func scopedRoomCopyBodies(t *testing.T, a *App, group string) []string {
	t.Helper()
	var out []string
	err := a.busHost().With(func(b *bus.Bus) error {
		rows, err := b.RoomMessages(context.Background(), group, 40)
		for _, m := range rows {
			if strings.HasPrefix(m.Text, "Copy for ") {
				out = append(out, m.Text)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestScopedLeadCopyAudienceChanges(t *testing.T) {
	for _, route := range []string{"same", "removed", "changed", "initial-none"} {
		t.Run(route, func(t *testing.T) {
			a, s, _, _ := scopedCopyTeam(t)
			cap := a.transcriptCapture()
			old, err := a.ChatLead(s.ID())
			if err != nil || old == nil {
				t.Fatal("missing original lead")
			}
			if route == "initial-none" {
				if err = a.ClearTeamLead(s.ID()); err != nil {
					t.Fatal(err)
				}
			}
			first := a.prepareScopedLeadCopy(s, "first person question", 0)
			p := sessionhost.NewPrompt("first person question", nil).WithLeadCopy(first)
			s.StartTurn(&p)
			a.bindLeadCopy(s, &p, cap.RecordPrompt(s, &p))
			cap.RecordMessage(s, "agent", "first answer", false, false)
			var nextGroup string
			switch route {
			case "removed":
				if err = a.ClearTeamLead(s.ID()); err != nil {
					t.Fatal(err)
				}
			case "changed":
				c := newTestProviderConnection()
				c.newIDs = []string{"codex:replacement-lead"}
				setTestConnection(a, "codex", c)
				t.Cleanup(c.Close)
				info, err := a.NewSessionAt(s.Cwd())
				if err != nil {
					t.Fatal(err)
				}
				nextGroup, err = a.SetTeamLead(s.ID(), info.ID)
				if err != nil {
					t.Fatal(err)
				}
			case "initial-none":
				nextGroup, err = a.SetTeamLead(s.ID(), old.Chat)
				if err != nil {
					t.Fatal(err)
				}
			}
			steer := sessionhost.NewPrompt("confirmed person steer", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "confirmed person steer", 0))
			a.bindLeadCopy(s, &steer, cap.RecordPrompt(s, &steer))
			cap.RecordMessage(s, "agent", "second answer", false, false)
			end := cap.RecordTurnEnd(s, nil, "end_turn")
			a.copyScopedAnswerToLead(s, end)
			a.copyScopedAnswerToLead(s, end)
			got := scopedRoomCopyBodies(t, a, old.Group)
			if route == "same" {
				if len(got) != 1 || !strings.Contains(got[0], "first person question\n\nconfirmed person steer") || !strings.Contains(got[0], "first answer\n\nsecond answer") {
					t.Fatalf("same audience copy mismatch %v", got)
				}
			} else {
				if len(got) != 0 {
					t.Fatal("mixed audience copy reached former lead")
				}
				if nextGroup != "" && nextGroup != old.Group && len(scopedRoomCopyBodies(t, a, nextGroup)) != 0 {
					t.Fatal("mixed audience copy reached replacement lead")
				}
			}
		})
	}
}

func TestScopedLeadCopyTwoPreSendFailuresAndDuplicateCompletion(t *testing.T) {
	a, s, _, _ := scopedCopyTeam(t)
	ctx := context.Background()
	cap := a.transcriptCapture()
	var ends []*sessionhost.TurnMessageRef
	var group string
	for _, word := range []string{"ALPHA", "BETA"} {
		intent := a.prepareScopedLeadCopy(s, "question "+word, 0)
		group = intent.Group
		p := sessionhost.NewPrompt("question "+word, nil).WithLeadCopy(intent)
		s.StartTurn(&p)
		a.bindLeadCopy(s, &p, cap.RecordPrompt(s, &p))
		cap.RecordMessage(s, "agent", "answer "+word, false, false)
		ends = append(ends, cap.RecordTurnEnd(s, nil, "end_turn"))
	}
	real := a.foundation
	root := t.TempDir()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	missing, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Close()
	a.foundation = missing
	for _, end := range ends {
		a.copyScopedAnswerToLead(s, end)
	}
	a.foundation = real
	if len(scopedRoomCopyBodies(t, a, group)) != 0 {
		t.Fatal("pre-send read failure posted")
	}
	for _, i := range []int{1, 0, 1, 0} {
		a.copyScopedAnswerToLead(s, ends[i])
	}
	got := scopedRoomCopyBodies(t, a, group)
	if len(got) != 2 {
		t.Fatalf("expected two independent copies, got %d", len(got))
	}
	for _, body := range got {
		if strings.Contains(body, "ALPHA") && strings.Contains(body, "BETA") {
			t.Fatal("retry mixed turns")
		}
	}
	if !strings.Contains(got[0], "BETA") || !strings.Contains(got[1], "ALPHA") {
		t.Fatal("retry order or identity lost")
	}
}

func TestScopedLeadCopySendAttemptConsumesEvenOnError(t *testing.T) {
	a, s, _, _ := scopedCopyTeam(t)
	cap := a.transcriptCapture()
	intent := a.prepareScopedLeadCopy(s, "question", 0)
	intent.Group = "missing-invented-team-room"
	p := sessionhost.NewPrompt("question", nil).WithLeadCopy(intent)
	s.StartTurn(&p)
	a.bindLeadCopy(s, &p, cap.RecordPrompt(s, &p))
	cap.RecordMessage(s, "agent", "answer", false, false)
	end := cap.RecordTurnEnd(s, nil, "end_turn")
	a.copyScopedAnswerToLead(s, end)
	if _, ok := a.scopedLeadCopies.Load(scopedLeadKey(s, *end)); ok {
		t.Fatal("potentially committed send remained retryable")
	}
	a.copyScopedAnswerToLead(s, end)
}

func TestScopedLeadCopyFallbackAudienceIsIndependent(t *testing.T) {
	for _, route := range []string{"removed", "changed"} {
		t.Run(route, func(t *testing.T) {
			a, s, _, _ := scopedCopyTeam(t)
			cap := a.transcriptCapture()
			old, err := a.ChatLead(s.ID())
			if err != nil || old == nil {
				t.Fatal("missing original lead")
			}
			p := sessionhost.NewPrompt("original question", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "original question", 0))
			s.StartTurn(&p)
			a.bindLeadCopy(s, &p, cap.RecordPrompt(s, &p))
			cap.RecordMessage(s, "agent", "original answer", false, false)
			var newGroup string
			if route == "removed" {
				if err = a.ClearTeamLead(s.ID()); err != nil {
					t.Fatal(err)
				}
			} else {
				c := newTestProviderConnection()
				c.newIDs = []string{"codex:fallback-lead"}
				setTestConnection(a, "codex", c)
				t.Cleanup(c.Close)
				info, err := a.NewSessionAt(s.Cwd())
				if err != nil {
					t.Fatal(err)
				}
				newGroup, err = a.SetTeamLead(s.ID(), info.ID)
				if err != nil {
					t.Fatal(err)
				}
			}
			// An unconfirmed steer carries its route, but no persisted prompt
			// belongs to the current turn. It is admitted as a subsequent prompt.
			fallback := sessionhost.NewPrompt("fallback question", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "fallback question", 0))
			fallback = fallback.AsLateSteer(1, 1)
			stored, ok := fallback.Stored()
			if !ok {
				t.Fatal("fallback not retained")
			}
			fallback = sessionhost.PromptFromStored(stored)
			a.copyScopedAnswerToLead(s, cap.RecordTurnEnd(s, nil, "end_turn"))
			first := scopedRoomCopyBodies(t, a, old.Group)
			if len(first) != 1 || !strings.Contains(first[0], "original answer") || strings.Contains(first[0], "fallback") {
				t.Fatal("unconfirmed steer affected original copy")
			}
			s.StartTurn(&fallback)
			a.bindLeadCopy(s, &fallback, cap.RecordPrompt(s, &fallback))
			cap.RecordMessage(s, "agent", "fallback answer", false, false)
			a.copyScopedAnswerToLead(s, cap.RecordTurnEnd(s, nil, "end_turn"))
			if len(scopedRoomCopyBodies(t, a, old.Group)) != 1 {
				t.Fatal("fallback copied to former lead")
			}
			if newGroup != "" {
				got := scopedRoomCopyBodies(t, a, newGroup)
				if len(got) != 1 || !strings.Contains(got[0], "fallback answer") || strings.Contains(got[0], "original") {
					t.Fatal("fallback not copied independently")
				}
			}
		})
	}
}
