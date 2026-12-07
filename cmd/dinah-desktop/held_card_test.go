package main

import (
	"context"
	"testing"
	"time"

	"studio/internal/bus"
	"studio/internal/sessionhost"
)

// The held card says plainly why the chat did not open and how many messages
// wait, with no identifiers. Its sentences are all in held_card_text.go, where
// Paul's final wording goes (proposed 6 December 2026, awaiting his ruling).
func TestHeldOpeningBodyWording(t *testing.T) {
	for _, c := range []struct {
		provider string
		count    int
		stage    string
		want     string
	}{
		{"codex", 1, "opening", "Codex did not answer when the chat was opened. 1 message is waiting."},
		{"codex", 8, "failed", "Codex could not be started. Check that it is installed and signed in. 8 messages are waiting."},
		{"claude", 0, "opening", "Claude did not answer when the chat was opened. No messages are waiting."},
		{"", 2, "failed", "The agent could not be started. Check that it is installed and signed in. 2 messages are waiting."},
	} {
		if got := heldCardBody(c.provider, c.count, c.stage); got != c.want {
			t.Errorf("%s, count %d, stage %s: got %q, want %q", c.provider, c.count, c.stage, got, c.want)
		}
	}
	if got := heldCardTitle("Parser Team Lead"); got != "Messages Held for Parser Team Lead" {
		t.Errorf("title %q", got)
	}
}

// Only an opening that never finished or failed, with no transfer and a
// retry that is allowed, gets the held card.
func TestHeldOpeningStageRules(t *testing.T) {
	for _, c := range []struct {
		stage    string
		transfer bool
		retry    bool
		want     bool
	}{
		{"opening", false, true, true},
		{"failed", false, true, true},
		{"routing-recovery", false, false, false},
		{"routing-recovery", false, true, false},
		{"opening", true, true, false},
		{"failed", false, false, false},
	} {
		if got := heldOpening(c.stage, c.transfer, c.retry); got != c.want {
			t.Errorf("stage %s, transfer %v, retry %v: got %v", c.stage, c.transfer, c.retry, got)
		}
	}
}

func holdChat(t *testing.T, a *App, origin, recipient, cwd, stage string, created time.Time) {
	t.Helper()
	route := sessionhost.WakeRoute{Origin: origin, Target: origin, Recipient: recipient, TargetRecipient: recipient, Cwd: cwd, Provider: "codex", Title: "Parser Team Lead"}
	if err := writeWaitingChats(map[string]sessionhost.WakeFailure{origin: {Route: route, Attempt: "held-attempt", Stage: stage, Error: "The previous opening has no confirmed completion.", Created: created}}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWaitingChatState(); err != nil {
		t.Fatal(err)
	}
}

// A held opening gets the short card, and Dismiss hides it until another
// message is held for the chat.
func TestHeldOpeningCardAndDismissUntilAnotherMessage(t *testing.T) {
	a, _ := providerTestApp(t)
	origin := "codex:parser-lead"
	recipient, cwd := closedChat(t, a, origin, "Parser Team Lead")
	created := time.Date(2026, 11, 21, 8, 33, 0, 0, time.UTC)
	holdChat(t, a, origin, recipient, cwd, "opening", created)
	cards, err := a.Notifications()
	if err != nil || len(cards) != 1 {
		t.Fatal(cards, err)
	}
	card := cards[0]
	want := heldCardBody(card.OriginProvider, 1, "opening")
	// The card carries no identifiers: no chat or recipient IDs, targets or stages.
	if !card.HeldOpening || card.Title != "Messages Held for Parser Team Lead" || card.Body != want || !card.RetryAllowed || len(card.Details) != 0 {
		t.Fatalf("held card: %+v", card)
	}
	again, err := a.Notifications()
	if err != nil || len(again) != 1 || again[0].IncidentVersion != card.IncidentVersion {
		t.Fatal("the version changed with nothing new", again, err)
	}
	if err := a.DismissNotification(card.ID); err != nil {
		t.Fatal(err)
	}
	if cards, err := a.Notifications(); err != nil || len(cards) != 0 {
		t.Fatal("dismiss did not hide the card", cards, err)
	}
	if cards, err := a.Notifications(); err != nil || len(cards) != 0 {
		t.Fatal("the card came back with nothing new", cards, err)
	}
	if err := a.busHost().With(func(b *bus.Bus) error {
		s, err := b.Session(context.Background(), recipient)
		if err != nil {
			return err
		}
		_, err = b.Send(context.Background(), bus.Sender{}, s.Address(), "Another question", nil, 0)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	cards, err = a.Notifications()
	if err != nil || len(cards) != 1 || cards[0].IncidentVersion == card.IncidentVersion || cards[0].Body != heldCardBody(card.OriginProvider, 2, "opening") {
		t.Fatal("another held message did not bring the card back", cards, err)
	}
}

// A failed opening says so; a hold that needs routing recovery keeps the
// card it had before.
func TestHeldCardStagesFailedAndRoutingRecovery(t *testing.T) {
	a, _ := providerTestApp(t)
	origin := "codex:parser-lead"
	recipient, cwd := closedChat(t, a, origin, "Parser Team Lead")
	created := time.Date(2026, 11, 21, 8, 33, 0, 0, time.UTC)
	holdChat(t, a, origin, recipient, cwd, "failed", created)
	cards, err := a.Notifications()
	if err != nil || len(cards) != 1 || !cards[0].HeldOpening || cards[0].Body != heldCardBody(cards[0].OriginProvider, 1, "failed") {
		t.Fatal("failed opening", cards, err)
	}
	holdChat(t, a, origin, recipient, cwd, "routing-recovery", created)
	cards, err = a.Notifications()
	if err != nil || len(cards) != 1 || cards[0].HeldOpening || cards[0].Title == heldCardTitle("Parser Team Lead") || cards[0].Body != "1 message is waiting. Recover this original chat or remove it." {
		t.Fatal("routing recovery lost its card", cards, err)
	}
}
