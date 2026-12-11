package main

import (
	"context"
	"testing"
	"time"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

// The ordinary completion path admits a bounded retry even if the next
// person's prompt never arrives. Exhaustion and shutdown release its owner.
func TestScopedLeadCopyRetryExhaustionAndCancellation(t *testing.T) {
	for _, shutdown := range []bool{false, true} {
		name := "exhaustion"
		if shutdown {
			name = "shutdown"
		}
		t.Run(name, func(t *testing.T) {
			a, s, _, _ := scopedCopyTeam(t)
			cap := a.transcriptCapture()
			intent := a.prepareScopedLeadCopy(s, "invented question", 0)
			p := sessionhost.NewPrompt("invented question", nil).WithLeadCopy(intent)
			s.StartTurn(&p)
			a.bindLeadCopy(s, &p, cap.RecordPrompt(s, &p))
			cap.RecordMessage(s, "agent", "invented answer", false, false)
			end := cap.RecordTurnEnd(s, nil, "end_turn")
			real := a.foundation
			root := t.TempDir()
			ctx := context.Background()
			if err := foundation.InitFresh(ctx, root); err != nil {
				t.Fatal(err)
			}
			missing, err := foundation.Open(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			defer missing.Close()
			a.foundation = missing
			a.finishScopedLeadCopy(s, end)
			key := scopedLeadKey(s, *end)
			if _, ok := a.scopedLeadCopies.Load(key); !ok {
				t.Fatal("pre-send failure lost its turn before retry")
			}
			if shutdown {
				a.stopScopedLeadRetries()
			}
			// Close joins the admitted retry worker. In exhaustion, it must
			// complete the bounded schedule; in shutdown it is cancelled.
			if !a.turnIO().Close(6 * time.Second) {
				t.Fatal("retry worker did not finish")
			}
			a.foundation = real
			if _, ok := a.scopedLeadCopies.Load(key); ok {
				t.Fatal("retained reference survived retry termination")
			}
			if len(scopedRoomCopyBodies(t, a, intent.Group)) != 0 {
				t.Fatal("failed copy posted")
			}
		})
	}
}

func TestScopedLeadCopyMissingTerminalDiscardsOnlyCurrentTurn(t *testing.T) {
	a, s, _, _ := scopedCopyTeam(t)
	cap := a.transcriptCapture()
	makeTurn := func(text string) *sessionhost.TurnMessageRef {
		p := sessionhost.NewPrompt(text, nil).WithLeadCopy(a.prepareScopedLeadCopy(s, text, 0))
		s.StartTurn(&p)
		a.bindLeadCopy(s, &p, cap.RecordPrompt(s, &p))
		cap.RecordMessage(s, "agent", "answer "+text, false, false)
		return cap.RecordTurnEnd(s, nil, "end_turn")
	}
	earlier := makeTurn("earlier")
	later := makeTurn("later")
	// A failed terminal store write supplies the owner identity with no key.
	missing := *later
	missing.Key.Seq = 0
	a.finishScopedLeadCopy(s, &missing)
	if _, ok := a.scopedLeadCopies.Load(scopedLeadKey(s, *later)); ok {
		t.Fatal("missing terminal left retained owner")
	}
	if _, ok := a.scopedLeadCopies.Load(scopedLeadKey(s, *earlier)); !ok {
		t.Fatal("missing terminal removed unrelated earlier turn")
	}
	a.finishScopedLeadCopy(s, earlier)
	if _, ok := a.scopedLeadCopies.Load(scopedLeadKey(s, *earlier)); ok {
		t.Fatal("valid earlier completion retained")
	}
}
