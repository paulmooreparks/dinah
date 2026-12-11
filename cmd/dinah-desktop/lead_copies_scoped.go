package main

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"unicode"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

type scopedLeadPrompt struct {
	ref    sessionhost.TurnMessageRef
	intent sessionhost.LeadCopyIntent
}
type scopedLeadCopy struct {
	mu             sync.Mutex
	attempt        sync.Mutex
	prompts        []scopedLeadPrompt
	terminal       *sessionhost.TurnMessageRef
	retryScheduled bool
}
type scopedLeadTurnKey struct {
	owner      *Session
	attachment string
	generation int64
	turn       uint64
}

func scopedLeadKey(s *Session, ref sessionhost.TurnMessageRef) scopedLeadTurnKey {
	return scopedLeadTurnKey{s, ref.Session, ref.Generation, ref.Turn}
}
func sameLeadTurn(a, b sessionhost.TurnMessageRef) bool {
	return a.Key.ChatID == b.Key.ChatID && a.Session == b.Session &&
		a.Generation == b.Generation && a.Turn == b.Turn
}

// Bind only a person prompt that actually made a persisted row. Queued and
// unconfirmed steers cannot enter this turn's copy before they are recorded.
func (a *App) bindLeadCopy(s *Session, p *prompt, ref *sessionhost.TurnMessageRef) {
	intent := p.LeadCopy()
	if intent == nil || ref == nil || ref.Turn == 0 {
		return
	}
	key := scopedLeadKey(s, *ref)
	v, _ := a.scopedLeadCopies.LoadOrStore(key, &scopedLeadCopy{})
	pending := v.(*scopedLeadCopy)
	pending.mu.Lock()
	defer pending.mu.Unlock()
	if pending.terminal != nil {
		return
	}
	for _, prior := range pending.prompts {
		if prior.ref.Key == ref.Key {
			return
		}
	}
	pending.prompts = append(pending.prompts, scopedLeadPrompt{*ref, *intent})
}

// A known failure before posting leaves this exact completed turn retryable.
// The map entry is consumed immediately before the bus send, whose result
// may be ambiguous if its commit succeeded but hydrating the message failed.
func (a *App) copyScopedAnswerToLead(s *Session, end *sessionhost.TurnMessageRef) bool {
	return a.attemptScopedLeadCopy(context.Background(), s, end)
}

func (a *App) attemptScopedLeadCopy(ctx context.Context, s *Session, end *sessionhost.TurnMessageRef) bool {
	if end == nil {
		return false
	}
	key := scopedLeadKey(s, *end)
	v, ok := a.scopedLeadCopies.Load(key)
	if !ok {
		return false
	}
	pending := v.(*scopedLeadCopy)
	// Only attempts for this exact completed turn serialize. The binding
	// mutex is never held during a store read or bus operation.
	pending.attempt.Lock()
	defer pending.attempt.Unlock()
	if current, ok := a.scopedLeadCopies.Load(key); !ok || current != pending {
		return false
	}
	if end.Key.Seq <= 0 {
		a.scopedLeadCopies.CompareAndDelete(key, pending)
		return false
	}
	pending.mu.Lock()
	if len(pending.prompts) == 0 {
		pending.mu.Unlock()
		return false
	}
	if pending.terminal != nil && *pending.terminal != *end {
		pending.mu.Unlock()
		return false
	}
	terminal := *end
	pending.terminal = &terminal
	prompts := append([]scopedLeadPrompt(nil), pending.prompts...)
	pending.mu.Unlock()
	sort.Slice(prompts, func(i, j int) bool { return prompts[i].ref.Key.Seq < prompts[j].ref.Key.Seq })
	first := prompts[0]
	if !sameLeadTurn(first.ref, terminal) || first.ref.Key.Seq >= terminal.Key.Seq {
		a.scopedLeadCopies.CompareAndDelete(key, pending)
		logf("bus", "warning", "lead copy for chat %s has mismatched turn boundaries", s.ID())
		return false
	}
	intent := first.intent
	copy := pendingLeadCopy{group: intent.Group, lead: intent.Lead, leadTitle: intent.LeadTitle, member: intent.Member}
	for _, p := range prompts {
		// No recipient is also an audience change. A mixed-audience answer
		// cannot be partitioned reliably, so suppress the whole passive copy.
		if !sameLeadTurn(p.ref, terminal) || p.ref.Key.Seq >= terminal.Key.Seq ||
			p.intent.Group != intent.Group || p.intent.Lead != intent.Lead {
			a.scopedLeadCopies.CompareAndDelete(key, pending)
			return false
		}
		copy.wrote = append(copy.wrote, p.intent.Wrote)
	}
	if copy.group == "" || copy.lead == "" {
		a.scopedLeadCopies.CompareAndDelete(key, pending)
		return false
	}
	if ctx.Err() != nil {
		return true
	}
	answer, err := readScopedLeadAnswer(ctx, a.foundation, first.ref, terminal, intent.Member)
	if err == nil {
		err = a.busHost().With(func(b *bus.Bus) error {
			// Only consume once the send is about to be attempted.
			if err := ctx.Err(); err != nil {
				return err
			}
			if !a.scopedLeadCopies.CompareAndDelete(key, pending) {
				return nil
			}
			_, err := b.SendPassiveToRecipients(ctx, bus.Sender{}, "#"+copy.group,
				leadCopyTextWithAnswer(copy, b.PersonName(), answer), []string{copy.lead})
			return err
		})
	}
	if err != nil {
		logf("bus", "warning", "the copy for %s of the person's exchange with %s could not be posted: %v", copy.leadTitle, copy.member, err)
	}
	// An error is retryable only while the exact pending entry survived.
	// It is gone before any possibly committed send.
	current, retained := a.scopedLeadCopies.Load(key)
	return err != nil && retained && current == pending
}

var errLeadPrefixComplete = errors.New("lead copy prefix complete")

// The former transcript copy trimmed each nonempty agent row, joined rows
// with two newlines, and clipped by Unicode scalar count. Retain that exact
// prefix while reading bounded text chunks, including whitespace across chunk
// and row boundaries. Memory usage does not grow with the response length.
func readScopedLeadAnswer(ctx context.Context, store *foundation.Store, first, end sessionhost.TurnMessageRef, member string) (string, error) {
	if !sameLeadTurn(first, end) || first.Key.Seq <= 0 || first.Key.Seq >= end.Key.Seq {
		return "", errors.New("invalid lead copy turn boundaries")
	}
	chat, err := store.Chat(ctx, first.Key.ChatID)
	if err != nil {
		return "", err
	}
	if chat.Generation != first.Generation || chat.ActiveSessionID != first.Session {
		return "", errors.New("lead copy provider attachment changed")
	}
	const capRunes = leadCopyLimit + 1
	prefix := make([]rune, 0, capRunes)
	appendRune := func(r rune) {
		if len(prefix) < capRunes {
			prefix = append(prefix, r)
		}
	}
	err = store.WalkMessageRange(ctx, first.Key.ChatID, first.Key.Seq, end.Key.Seq, func(m foundation.Message) error {
		if m.Role != "agent" || m.SessionID != first.Session {
			return nil
		}
		// Capture stamps text rows; picture-only rows may lack metadata.
		if len(m.Metadata) > 0 {
			var meta struct {
				HostTurn uint64 `json:"hostTurn"`
			}
			if err := json.Unmarshal(m.Metadata, &meta); err != nil {
				return err
			}
			if meta.HostTurn != 0 && meta.HostTurn != first.Turn {
				return nil
			}
		}
		started := false
		whitespace := make([]rune, 0, capRunes)
		offset := int64(0)
		for {
			part, err := store.ReadText(ctx, m.MessageKey, "text", offset)
			if err != nil {
				return err
			}
			for _, r := range part.Text {
				if unicode.IsSpace(r) {
					if started && len(whitespace) < capRunes {
						whitespace = append(whitespace, r)
					}
					continue
				}
				if !started {
					if len(prefix) > 0 {
						appendRune('\n')
						appendRune('\n')
					}
					started = true
				}
				for _, w := range whitespace {
					appendRune(w)
				}
				whitespace = whitespace[:0]
				appendRune(r)
				if len(prefix) == capRunes {
					return errLeadPrefixComplete
				}
			}
			if part.Done {
				return nil
			}
			if part.Next <= offset {
				return errors.New("lead copy text read did not advance")
			}
			offset = part.Next
		}
	})
	if err != nil && !errors.Is(err, errLeadPrefixComplete) {
		return "", err
	}
	if len(prefix) > leadCopyLimit {
		return string(prefix[:leadCopyLimit]) + "\n\n(The rest is in " + member + "'s chat.)", nil
	}
	return string(prefix), nil
}
