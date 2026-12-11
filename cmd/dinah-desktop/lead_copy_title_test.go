package main

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestLeadTitleStreamMatchesVisibleTitle(t *testing.T) {
	token := "dinah-applet-v1:" + strings.Repeat("A", 26) + "." + strings.Repeat("B", 26)
	cases := []string{
		"\n\t  One   ordinary line\nSecond",
		strings.Repeat("界", 60),
		strings.Repeat("界", 61),
		strings.Repeat(" ", 130000) + "First words after whitespace",
		strings.Repeat(" ", 130000) + "First words after whitespace\n" + strings.Repeat("later", 90000),
		"First " + strings.Repeat("words ", 1000),
		" \n[Dinah chat: fixture]\n" + token + " good",
		"dinah-app[Dinah chat: fixture]let-v1:" + strings.Repeat("A", 26) + "." + strings.Repeat("B", 26) + " safe",
		"[Dinah tu[Dinah chat: fixture]rn: fixture]\nSafe line",
		"Safe first line\n" + appletContextHeading + token,
		appletContextHeading + token,
		"\n\t[Dinah chat: fixture]\n\n" + token + " end",
	}
	for i, raw := range cases {
		want := titleOf(visibleConversationText(raw))
		for _, size := range []int{1, 7, 64, 4096, foundation.ChunkBytes} {
			var stream leadTitleStream
			got := ""
			for offset := 0; offset < len(raw); {
				end := min(len(raw), offset+size)
				for end < len(raw) && !utf8.RuneStart(raw[end]) {
					end++
				}
				value, done := stream.feed(raw[offset:end], end == len(raw))
				if done {
					got = value
					break
				}
				offset = end
			}
			if got != want {
				t.Fatalf("case %d chunk %d: got %q want %q", i, size, got, want)
			}
		}
	}
}

func TestScopedLeadCopyMarkerTitleLongHistory(t *testing.T) {
	a, s, _, _ := scopedCopyTeam(t)
	ctx := context.Background()
	// A long original first prompt has a title after two store chunks. The
	// remaining 1199 messages cannot contribute to title recovery.
	first := strings.Repeat(" ", 2*foundation.ChunkBytes+7) + "\n  Invented safe first prompt\n" + strings.Repeat("ignored ", 20000)
	for i := 0; i < 1200; i++ {
		role, text := "agent", strings.Repeat("invented history ", 64)
		if i == 0 {
			role, text = "you", first
		}
		if i == 100 {
			role, text = "you", "later prompt cannot name the chat"
		}
		if _, err := a.foundation.AppendMessage(ctx, foundation.MessageInput{ChatID: s.ID(), SessionID: s.ProviderSessionID(), EventID: foundation.NewID(), Role: role, Text: strings.NewReader(text)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, title := range []string{"Invented ordinary title", "functions.applet_discover invented provider title"} {
		if err := a.foundation.SetTitle(ctx, s.ID(), title); err != nil {
			t.Fatal(err)
		}
		intent := a.prepareScopedLeadCopy(s, "Accepted person question", 0)
		want := title
		if fromAppletContext(title) {
			want = "Invented safe first prompt"
		}
		if intent == nil || intent.Member != want {
			t.Fatalf("safe title got %+v want %q", intent, want)
		}
		p := sessionhost.NewPrompt("Accepted person question", nil).WithLeadCopy(intent)
		stored, ok := p.Stored()
		if !ok {
			t.Fatal("queued intent missing")
		}
		p = sessionhost.PromptFromStored(stored)
		p = p.AsLateSteer(1, 1)
		if p.LeadCopy().Member != want {
			t.Fatal("queued steer title lost")
		}
		s.StartTurn(&p)
		cap := a.transcriptCapture()
		a.bindLeadCopy(s, &p, cap.RecordPrompt(s, &p))
		steer := sessionhost.NewPrompt("Additional steer", nil).WithLeadCopy(a.prepareScopedLeadCopy(s, "Additional steer", 0))
		a.bindLeadCopy(s, &steer, cap.RecordPrompt(s, &steer))
		cap.RecordMessage(s, "agent", "Invented answer", false, false)
		a.copyScopedAnswerToLead(s, cap.RecordTurnEnd(s, nil, "end_turn"))
		copies := scopedRoomCopyBodies(t, a, intent.Group)
		if len(copies) == 0 {
			t.Fatal("missing copy")
		}
		body := copies[len(copies)-1]
		if !strings.Contains(body, want) || strings.Contains(body, "functions.applet_discover") {
			t.Fatal("unsafe copied title")
		}
	}
}

func TestLeadCopyLegacyMarkerTitle(t *testing.T) {
	a, _, s, _, _, _ := teamApp(t)
	a.mu.Lock()
	if a.settings.SessionTitles == nil {
		a.settings.SessionTitles = map[string]string{}
	}
	a.settings.SessionTitles[s.ID()] = "functions.applet_discover provider title"
	a.mu.Unlock()
	if err := writeTranscript(&sessionhost.Transcript{SessionID: s.ID(), Provider: s.Provider(), Workspace: s.Cwd(), Complete: true, Messages: []ConversationMessage{{Role: "you", Text: "Legacy safe first prompt"}}}); err != nil {
		t.Fatal(err)
	}
	got := a.leadCopyMemberTitle(s.ID())
	if got != "Legacy safe first prompt" {
		t.Fatalf("legacy fallback %q", got)
	}
}
