package bushost

import (
	_ "embed"
	"maps"
	"slices"
	"time"
)

//go:embed scheduler.go
var SchedulerSource []byte

const BackgroundSlots = 8
const MaxBackgroundSlots = 64
const ConnectPatience = 2 * time.Minute

// RetryCap bounds the wait between openings made again for one message. An
// opening that ended without a reported failure and without the chat taking
// the message is made again after ConnectPatience, then after twice as long
// each time, up to RetryCap. On 7 December 2026 such an opening left a chat
// unopened for eight hours, until a newer message arrived. An opening that
// failed with an error is not made again for the same message: its failure
// was reported to the sender.
const RetryCap = 30 * time.Minute

// The chats of groups are opened in the background when the window starts, so
// a mention finds them ready (docs/plans/group-reopen.md). At most WarmChats
// are opened, WarmConcurrency at a time, and they do not use the
// BackgroundSlots, which are for chats opened by a message. Only groups with
// a message in the last WarmWithin are considered.
const (
	WarmChats       = 4
	WarmConcurrency = 2
	WarmWithin      = 7 * 24 * time.Hour
)

// Scheduler contains only scheduling state. Every read and mutation requires
// caller serialization, including the caller's live-session snapshot and any
// completion updates to that snapshot. It never calls the host. Returned maps
// and decisions are copies. The desktop uses App.mu for this transaction.
type Scheduler struct {
	backgroundLimit int
	windows         map[string]bool
	known           bool
	queue           []queuedWake
	connecting      map[string]request
	tried           map[string]attempt
	failed          map[string]failure
	warmQueue       []Decision
	warmed          bool
}

// SetBackgroundLimit changes admission only. Existing chats keep their places.
func (s *Scheduler) SetBackgroundLimit(limit int) { s.backgroundLimit = limit }

func (s *Scheduler) BackgroundLimit() int {
	if s.backgroundLimit < 1 || s.backgroundLimit > MaxBackgroundSlots {
		return BackgroundSlots
	}
	return s.backgroundLimit
}

type request struct {
	at         time.Time
	background bool
	warm       bool
}

// attempt is the newest message an opening was made for, when the latest
// opening for it was made, and how many times it has been made again.
type attempt struct {
	newest  int64
	at      time.Time
	retries int
}
type queuedWake struct {
	chat   string
	newest int64
}
type failure struct {
	at  time.Time
	err error
}

// Decision is a chat to open. Retry counts the openings already made for its
// newest message, 0 for the first.
type Decision struct {
	Chat, Path string
	Background bool
	Retry      int
}
type Completion struct{ Asked, Background, Window, Warm bool }

func (s *Scheduler) SetWindows(ids []string) {
	s.windows = make(map[string]bool, len(ids))
	for _, id := range ids {
		s.windows[id] = true
	}
	s.known = true
}
func (s *Scheduler) Windows() (bool, map[string]bool) { return s.known, maps.Clone(s.windows) }
func (s *Scheduler) Known() bool                      { return s.known }
func (s *Scheduler) HasWindow(id string) bool         { return s.windows[id] }
func (s *Scheduler) FailedSince(id string, since time.Time) error {
	f, ok := s.failed[id]
	if !ok || f.at.Before(since) {
		return nil
	}
	return f.err
}

// BackgroundPending counts the connects that use the background slots, which
// a warm connect does not.
func (s *Scheduler) BackgroundPending() int {
	n := 0
	for _, r := range s.connecting {
		if r.background && !r.warm {
			n++
		}
	}
	return n
}

// PendingOpen identifies the scheduler reservation for an opening. An early
// published conversation and its still-pending reservation consume one slot.
func (s *Scheduler) PendingOpen(chat string) (background, warm bool) {
	r := s.connecting[chat]
	return r.background, r.warm
}

// WarmPending counts the warm connects in progress.
func (s *Scheduler) WarmPending() int {
	n := 0
	for _, r := range s.connecting {
		if r.warm {
			n++
		}
	}
	return n
}

// Warmed reports whether the warm pass has been made, which happens once
// while the window runs.
func (s *Scheduler) Warmed() bool { return s.warmed }

// QueueWarm queues the chats to open at start, in order, at most WarmChats of
// them, and ends the pass: a later call does nothing. A chat already
// connecting or queued is left out.
func (s *Scheduler) QueueWarm(chats []Decision) {
	if s.warmed {
		return
	}
	s.warmed = true
	for _, d := range chats {
		if len(s.warmQueue) >= WarmChats {
			break
		}
		if _, asked := s.connecting[d.Chat]; asked || slices.ContainsFunc(s.queue, func(q queuedWake) bool { return q.chat == d.Chat }) {
			continue
		}
		// A chat with a window is warmed too, since the layout restores the
		// window with the saved copy only; it is not a background chat.
		d.Background = !s.windows[d.Chat]
		s.warmQueue = append(s.warmQueue, d)
	}
}

// NextWarm returns the next warm chat to connect while fewer than
// WarmConcurrency are connecting. open says whether a chat is already open,
// in which case it is dropped.
func (s *Scheduler) NextWarm(open func(chat string) bool, now time.Time) (Decision, bool) {
	for len(s.warmQueue) > 0 && s.WarmPending() < WarmConcurrency {
		d := s.warmQueue[0]
		s.warmQueue = s.warmQueue[1:]
		if _, asked := s.connecting[d.Chat]; asked || open(d.Chat) {
			continue
		}
		s.connecting[d.Chat] = request{at: now, background: d.Background, warm: true}
		return d, true
	}
	return Decision{}, false
}
func (s *Scheduler) Expire(now time.Time) {
	if s.connecting == nil {
		s.connecting = map[string]request{}
		s.tried = map[string]attempt{}
	}
	for id, r := range s.connecting {
		if now.Sub(r.at) >= ConnectPatience {
			delete(s.connecting, id)
		}
	}
}
func (s *Scheduler) Consider(chat, path string, newest int64, hidden, open bool, now time.Time) (Decision, bool) {
	if open {
		return Decision{}, false
	}
	_, asked := s.connecting[chat]
	queued := slices.IndexFunc(s.queue, func(pending queuedWake) bool { return pending.chat == chat })
	if queued >= 0 {
		// Eligibility can fall back to an older message when a newer one is
		// cancelled. The queue follows the current actionable snapshot.
		s.queue[queued].newest = newest
	}
	if asked || hidden || !s.due(chat, newest, now) {
		return Decision{}, false
	}
	if s.windows[chat] {
		if queued >= 0 {
			s.queue = slices.Delete(s.queue, queued, queued+1)
		}
		retry := s.admit(chat, newest, now)
		s.connecting[chat] = request{at: now}
		return Decision{Chat: chat, Path: path, Retry: retry}, true
	}
	if queued >= 0 {
		return Decision{}, false
	}
	s.queue = append(s.queue, queuedWake{chat: chat, newest: newest})
	return Decision{}, false
}

// Status says where a chat stands for the message numbered newest, for the log
// of wakes not made: "opening" while an opening it asked for runs, "queued"
// while it waits for a place, "tried" when an opening was already made for
// this message, and "" otherwise.
func (s *Scheduler) Status(chat string, newest int64) string {
	if _, asked := s.connecting[chat]; asked {
		return "opening"
	}
	if slices.ContainsFunc(s.queue, func(q queuedWake) bool { return q.chat == chat }) {
		return "queued"
	}
	if t := s.tried[chat]; t.newest >= newest && newest > 0 {
		return "tried"
	}
	return ""
}

// due reports whether an opening may be made for the message numbered newest:
// none has been made for it, or the last one ended without a reported failure
// and its wait (RetryCap) has passed while the message still waits.
func (s *Scheduler) due(chat string, newest int64, now time.Time) bool {
	t, ok := s.tried[chat]
	if !ok || t.newest < newest {
		return true
	}
	if f, failed := s.failed[chat]; failed && !f.at.Before(t.at) {
		return false
	}
	wait := RetryCap
	if t.retries < 5 {
		wait = min(ConnectPatience<<t.retries, RetryCap)
	}
	return now.Sub(t.at) >= wait
}

// admit records an opening made at now for the message numbered newest and
// returns how many were made for that message before it.
func (s *Scheduler) admit(chat string, newest int64, now time.Time) int {
	retries := 0
	if t, ok := s.tried[chat]; ok && t.newest >= newest {
		retries = t.retries + 1
		newest = t.newest
	}
	s.tried[chat] = attempt{newest: newest, at: now, retries: retries}
	return retries
}

// Waiting are the queued chats that still have a message waiting for them, in
// the order they queued. They are the chats that open when places free.
func (s *Scheduler) Waiting(paths map[string]string) []string {
	var out []string
	for _, pending := range s.queue {
		if _, waiting := paths[pending.chat]; waiting {
			out = append(out, pending.chat)
		}
	}
	return out
}
func (s *Scheduler) Next(paths map[string]string, liveBackground int, now time.Time) (Decision, bool) {
	for len(s.queue) > 0 && s.BackgroundPending()+liveBackground < s.BackgroundLimit() {
		pending := s.queue[0]
		chat := pending.chat
		s.queue = s.queue[1:]
		path, waiting := paths[chat]
		if !waiting {
			continue
		}
		if !s.due(chat, pending.newest, now) {
			continue
		}
		background := !s.windows[chat]
		// Waiting for capacity is not an attempted connection. Record the
		// attempt only on admission so temporary ineligibility stays retryable.
		retry := s.admit(chat, pending.newest, now)
		s.connecting[chat] = request{at: now, background: background}
		return Decision{Chat: chat, Path: path, Background: background, Retry: retry}, true
	}
	return Decision{}, false
}
func (s *Scheduler) Complete(chat string, err error, now time.Time) Completion {
	if err != nil {
		if s.failed == nil {
			s.failed = map[string]failure{}
		}
		s.failed[chat] = failure{now, err}
	} else {
		delete(s.failed, chat)
	}
	r, asked := s.connecting[chat]
	delete(s.connecting, chat)
	for i, c := range s.queue {
		if c.chat == chat && err == nil {
			s.queue = append(s.queue[:i:i], s.queue[i+1:]...)
			break
		}
	}
	return Completion{asked, r.background, s.windows[chat], r.warm}
}
