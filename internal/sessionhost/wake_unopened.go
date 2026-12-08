package sessionhost

import (
	"context"
	"time"

	"studio/internal/bus"
)

// WakeNoticeWait is how long a message asking a chat to answer may wait for a
// chat that is not open before its sender is told so. On 7 December 2026 a
// group post to a closed chat waited eight hours, and its sender believed the
// work had started.
const WakeNoticeWait = 5 * time.Minute

// wakeUnopened remembers, for each chat a message waits for that is not open,
// since when the wake pass has seen it so and when its senders were last
// looked up; mu guards it.
type wakeUnopened struct {
	since   map[string]time.Time
	checked map[string]time.Time
}

// noteUnopened tells each sender whose message has waited WakeNoticeWait for a
// chat that is still not open, once for that message. The chats that wait
// for a place in the background are left to noteWaiting, which tells their
// senders why. The senders of a chat are looked up at most once a minute.
func (a *BusChats) noteUnopened(ctx context.Context, b *bus.Bus, paths map[string]string) {
	now := a.host.Clock()
	a.mu.Lock()
	full := map[string]bool{}
	for _, chat := range a.runtime.WaitingWakesLocked(paths) {
		full[chat] = true
	}
	u := &a.unopened
	if u.since == nil {
		u.since, u.checked = map[string]time.Time{}, map[string]time.Time{}
	}
	for chat := range u.since {
		if _, waiting := paths[chat]; !waiting || full[chat] {
			delete(u.since, chat)
			delete(u.checked, chat)
		}
	}
	var due []string
	for chat := range paths {
		if full[chat] {
			continue
		}
		since, seen := u.since[chat]
		if !seen {
			u.since[chat] = now
			continue
		}
		if now.Sub(since) < WakeNoticeWait {
			continue
		}
		if last, looked := u.checked[chat]; looked && now.Sub(last) < time.Minute {
			continue
		}
		u.checked[chat] = now
		due = append(due, chat)
	}
	a.mu.Unlock()
	if a.host.SavedBusIdentity == nil {
		return
	}
	for _, chat := range due {
		target := a.host.SavedBusIdentity(chat)
		if target == "" {
			continue
		}
		senders, err := b.WakeSenders(ctx, target)
		if err != nil {
			a.log("error", "finding senders of unopened chat %s: %v", chat, err)
			continue
		}
		for _, sender := range senders {
			waited := now.Sub(sender.FirstAt)
			if sender.FirstAt.IsZero() || waited < WakeNoticeWait {
				continue
			}
			title := chat
			if session, err := b.Session(ctx, target); err == nil {
				title = session.Display()
			}
			if err := b.NotifyWakeUnopened(ctx, target, title, sender, waited); err != nil {
				a.log("error", "telling the sender of message %d that chat %s is not open: %v", sender.First, chat, err)
			}
		}
	}
}

func (a *BusChats) log(level, format string, args ...any) {
	if a.host.Log != nil {
		a.host.Log(level, format, args...)
	}
}
