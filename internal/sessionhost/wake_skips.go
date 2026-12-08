package sessionhost

import (
	"fmt"
	"time"
)

// WakeSkipWait is how long a chat a message waits for has to stay unwoken, for
// the same reason, before the log says so. A chat that is between the steps of
// an ordinary delivery is not written down.
const WakeSkipWait = time.Minute

// wakeSkips remembers, for each chat a message waits for that the wake pass did
// not open, why and since when, so the log says it once per reason
// (bus_chats.go). On 7 December 2026 two chats held messages that asked them
// to work for hours and the log said nothing about either.
type wakeSkips struct {
	chats map[string]wakeSkip
}

type wakeSkip struct {
	reason string
	since  time.Time
	logged bool
}

// note records that chat was not woken at now for reason, in state, and
// returns the log line when the reason has held for WakeSkipWait and has not
// been logged yet.
func (w *wakeSkips) note(now time.Time, chat, reason, state string) (string, bool) {
	if w.chats == nil {
		w.chats = map[string]wakeSkip{}
	}
	s, ok := w.chats[chat]
	if !ok || s.reason != reason {
		w.chats[chat] = wakeSkip{reason: reason, since: now}
		return "", false
	}
	if s.logged || now.Sub(s.since) < WakeSkipWait {
		return "", false
	}
	s.logged = true
	w.chats[chat] = s
	return fmt.Sprintf("chat %s has a message asking it to answer and was not woken for %s: %s (state: %s)", chat, now.Sub(s.since).Round(time.Second), reason, state), true
}

// keep forgets the chats that no longer have a message waiting.
func (w *wakeSkips) keep(waiting map[string]bool) {
	for chat := range w.chats {
		if !waiting[chat] {
			delete(w.chats, chat)
		}
	}
}

// wakeHold remembers why the whole wake pass opened no chat, and since when,
// so the log says it once the hold has lasted WakeSkipWait and says again
// when the pass opens chats again (bus_chats.go).
type wakeHold struct {
	reason string
	since  time.Time
	logged bool
}

// note records that the pass at now was held for reason, or ran when reason
// is empty, and returns the log line to write, if any.
func (h *wakeHold) note(now time.Time, reason string) (string, bool) {
	if reason == "" {
		line, ok := "", h.logged
		if ok {
			line = fmt.Sprintf("the wake pass opens chats again after %s: %s", now.Sub(h.since).Round(time.Second), h.reason)
		}
		*h = wakeHold{}
		return line, ok
	}
	if h.reason != reason {
		*h = wakeHold{reason: reason, since: now}
		return "", false
	}
	if h.logged || now.Sub(h.since) < WakeSkipWait {
		return "", false
	}
	h.logged = true
	return fmt.Sprintf("the wake pass has opened no chat for %s: %s", now.Sub(h.since).Round(time.Second), reason), true
}

// wakeState says, in words for the log, how a chat stood when it was not woken.
func wakeState(s *Conversation, opening string) string {
	if s == nil {
		if opening != "" {
			return "closed, " + opening
		}
		return "closed"
	}
	st := s.State()
	words := "closed"
	switch {
	case st.Parked:
		words = "parked"
	case st.Open:
		words = "open"
	}
	if st.Working {
		words += ", working"
	} else {
		words += ", idle"
	}
	if st.Switching {
		words += ", switching"
	}
	if !st.Ready {
		words += ", not ready"
	}
	if st.BusID == "" {
		words += ", off the bus"
	}
	if opening != "" {
		words += ", " + opening
	}
	return words
}
