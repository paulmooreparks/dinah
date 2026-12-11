package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func scopedCopyTeam(t *testing.T) (*App, *Session, string, string) {
	t.Helper()
	a, _, chat, lead, target, _ := teamAppConfigured(t, func(a *App) {
		root := t.TempDir()
		ctx := context.Background()
		if err := foundation.InitFresh(ctx, root); err != nil {
			t.Fatal(err)
		}
		store, err := foundation.Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		a.foundation = store
		t.Cleanup(func() { _ = store.Close() })
	})
	return a, chat, lead, target
}

func TestScopedLeadCopyRecordedTurnsAndSteer(t *testing.T) {
	a, s, lead, target := scopedCopyTeam(t)
	ctx := context.Background()
	capture := a.transcriptCapture()
	group := ""
	if err := a.busHost().With(func(b *bus.Bus) error { var e error; group, e = b.TeamGroup(ctx, lead); return e }); err != nil {
		t.Fatal(err)
	}
	copies := func() []bus.Message {
		t.Helper()
		var out []bus.Message
		if err := a.busHost().With(func(b *bus.Bus) error {
			ms, e := b.RoomMessages(ctx, group, 50)
			for _, m := range ms {
				if strings.HasPrefix(m.Text, "Copy for ") {
					out = append(out, m)
				}
			}
			return e
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	// Prepare both person submissions before either is recorded. A queued
	// prompt survives serialization but cannot affect the preceding copy.
	p := sessionhost.NewPrompt("first", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "first", 0))
	queued := sessionhost.NewPrompt("second", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "second", 1))
	saved, ok := queued.Stored()
	if !ok || saved.LeadCopy == nil {
		t.Fatal("queued intent missing")
	}
	encoded, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var restored sessionhost.StoredPrompt
	if err = json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	queued = sessionhost.PromptFromStored(restored)
	s.StartTurn(&p)
	capture.RecordMessage(s, "agent", "prior to person prompt", false, false)
	first := capture.RecordPrompt(s, &p)
	a.bindLeadCopy(s, &p, first)
	capture.RecordMessage(s, "agent", "  alpha  ", false, false)
	steer := sessionhost.NewPrompt("steer", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "steer", 0))
	a.bindLeadCopy(s, &steer, capture.RecordPrompt(s, &steer))
	capture.RecordMessage(s, "agent", "\n beta \t", false, false)
	end := capture.RecordTurnEnd(s, nil, "end_turn")
	if first == nil || end == nil {
		t.Fatal("missing persisted boundaries")
	}
	a.copyScopedAnswerToLead(s, end)
	a.copyScopedAnswerToLead(s, end)
	got := copies()
	if len(got) != 1 || !strings.Contains(got[0].Text, "first\n\nsteer") || !strings.Contains(got[0].Text, "alpha\n\nbeta") || strings.Contains(got[0].Text, "second") || strings.Contains(got[0].Text, "prior to person") {
		t.Fatalf("first copy mismatch: %+v", got)
	}
	s.StartTurn(&queued)
	a.bindLeadCopy(s, &queued, capture.RecordPrompt(s, &queued))
	a.copyScopedAnswerToLead(s, end) // a repeated earlier completion cannot consume the new intent
	capture.RecordMessage(s, "agent", "second answer", false, false)
	a.copyScopedAnswerToLead(s, capture.RecordTurnEnd(s, nil, "end_turn"))
	got = copies()
	if len(got) != 2 || !strings.Contains(got[1].Text, "second answer") || !strings.Contains(got[1].Text, "With 1 attachment") || strings.Contains(got[1].Text, "alpha") {
		t.Fatalf("second copy mismatch: %+v", got)
	}
	// An unrelated turn must not create a copy. A later accepted person
	// prompt with no reply still creates its one no-answer notice.
	unrelated := sessionhost.NewPrompt("internal", nil)
	s.StartTurn(&unrelated)
	a.bindLeadCopy(s, &unrelated, capture.RecordPrompt(s, &unrelated))
	capture.RecordMessage(s, "agent", "unrelated", false, false)
	a.copyScopedAnswerToLead(s, capture.RecordTurnEnd(s, nil, "end_turn"))
	if len(copies()) != 2 {
		t.Fatal("unrelated turn copied")
	}
	unanswered := sessionhost.NewPrompt("news?", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "news?", 0))
	s.StartTurn(&unanswered)
	a.bindLeadCopy(s, &unanswered, capture.RecordPrompt(s, &unanswered))
	a.copyScopedAnswerToLead(s, capture.RecordTurnEnd(s, nil, "end_turn"))
	got = copies()
	if len(got) != 3 || !strings.Contains(got[2].Text, "ended without an answer") || strings.Contains(got[2].Text, "unrelated") {
		t.Fatalf("unanswered mismatch: %+v", got)
	}
	if err := a.busHost().With(func(b *bus.Bus) error {
		if n, _, e := b.Doorbell(ctx, lead); e != nil || n != 0 {
			t.Fatalf("lead woke: %d %v", n, e)
		}
		for _, id := range []string{lead, target} {
			ms, _, e := b.Deliver(ctx, id, "UserPromptSubmit")
			if e != nil {
				return e
			}
			count := 0
			for _, m := range ms {
				if strings.HasPrefix(m.Text, "Copy for ") {
					count++
					if !m.Notice || m.Asked {
						t.Fatal("non-passive copy")
					}
				}
			}
			want := 0
			if id == lead {
				want = 3
			}
			if count != want {
				t.Fatalf("recipient %s: got %d want %d", id, count, want)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestScopedLeadCopyRangeAndUnicode(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	capture := a.transcriptCapture()
	p := sessionhost.NewPrompt("invented", nil)
	cases := [][]string{
		{"  alpha  ", "\t", "\nβeta\n"},
		{strings.Repeat("🦉", 6000) + "  " + strings.Repeat(" ", 70000)},
		{strings.Repeat("界", 5999), "next"},
		{"a" + strings.Repeat(" ", 70000) + "z"},
		{strings.Repeat(" ", 70000), "", "  end  "},
	}
	for i, parts := range cases {
		s.StartTurn(&p)
		first := capture.RecordPrompt(s, &p)
		for _, part := range parts {
			capture.RecordMessage(s, "agent", part, false, false)
		}
		end := capture.RecordTurnEnd(s, nil, "end_turn")
		capture.RecordMessage(s, "agent", "later row must be excluded", false, false)
		if first == nil || end == nil {
			t.Fatal("missing row boundaries")
		}
		got, err := readScopedLeadAnswer(context.Background(), store, *first, *end, "Invented")
		if err != nil {
			t.Fatal(err)
		}
		var trimmed []string
		for _, part := range parts {
			if v := strings.TrimSpace(part); v != "" {
				trimmed = append(trimmed, v)
			}
		}
		want := clipForLead(strings.Join(trimmed, "\n\n"), "Invented")
		if got != want {
			t.Fatalf("case %d: mismatch lengths %d vs %d", i, len(got), len(want))
		}
		invalid := *end
		invalid.Generation++
		if _, err = readScopedLeadAnswer(context.Background(), store, *first, invalid, "Invented"); err == nil {
			t.Fatal("accepted different generation")
		}
	}
}
