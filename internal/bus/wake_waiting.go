package bus

import (
	"context"
	"fmt"
	"time"
)

// WakeSender identifies an original sender whose actionable message still waits.
// First makes a notice idempotent when a watcher retries or restarts.
// FirstAt is when the first of its waiting messages was sent.
type WakeSender struct {
	Session string
	First   int64
	FirstAt time.Time
}

func (b *Bus) WakeSenders(ctx context.Context, target string) ([]WakeSender, error) {
	rows, err := b.db.QueryContext(ctx, `SELECT CASE WHEN m.from_session = '' THEN ? ELSE m.from_session END, MIN(m.id), MIN(m.created_at)
		FROM deliveries d JOIN messages m ON m.id = d.message_id
		JOIN sessions s ON d.recipient_kind = 'session' AND d.recipient = s.id
		WHERE s.id = ? AND s.removed_at IS NULL AND d.delivered_at IS NULL AND d.cancelled_at IS NULL
		AND m.kind NOT IN ('`+ResultKind+`', '`+MemberKind+`')
		AND (m.kind = '`+QuestionKind+`' OR `+budgetOpenSQL+`) AND `+askedSQL+`
		GROUP BY m.from_session ORDER BY MIN(m.id)`, Human, target)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WakeSender
	for rows.Next() {
		var sender WakeSender
		var first string
		if err := rows.Scan(&sender.Session, &sender.First, &first); err != nil {
			return nil, err
		}
		sender.FirstAt, _ = time.Parse(time.RFC3339Nano, first)
		out = append(out, sender)
	}
	return out, rows.Err()
}

// NotifyWakeWaiting sends a host notice, never a reply attributed to the person.
// The caller supplies a chat's display title, not a path or message contents.
func (b *Bus) NotifyWakeWaiting(ctx context.Context, target, title string, sender WakeSender, limit int) error {
	key := fmt.Sprintf("background-wait:%s:%s:%d", target, sender.Session, sender.First)
	if queued, err := b.ResultQueued(ctx, key); err != nil || queued {
		return err
	}
	text := fmt.Sprintf("%s has not been opened for your message because all %d places for background chats are in use. Its message remains queued and it will open when a place becomes available. This notice needs no reply.", title, limit)
	_, err := b.EnqueueResult(ctx, key, sender.Session, text)
	return err
}

// NotifyWakeUnopened tells a sender, once for its first waiting message, that
// the chat it asked to answer has not been opened for it after waited, while
// the window keeps trying. Without it a sender whose message to a closed chat
// was never delivered believed the work had started (7 December 2026). It is
// a host notice, never a reply attributed to the person.
func (b *Bus) NotifyWakeUnopened(ctx context.Context, target, title string, sender WakeSender, waited time.Duration) error {
	key := fmt.Sprintf("wake-unopened:%s:%s:%d", target, sender.Session, sender.First)
	if queued, err := b.ResultQueued(ctx, key); err != nil || queued {
		return err
	}
	text := fmt.Sprintf("%s has not been opened for your message %d, sent %d minutes ago. The message remains queued, and the window keeps trying to open the chat. This notice needs no reply.", title, sender.First, int(waited.Minutes()))
	_, err := b.EnqueueResult(ctx, key, sender.Session, text)
	return err
}

// WokenSessions returns the chats a message asks to answer and has not yet
// been taken by: the chat it was sent to, or the members of a group that it
// mentions or that everyone covers. Each comes with the title its sender
// knows it by. A send receipt uses it to say which of them have a held
// delivery, which only the window knows.
func (b *Bus) WokenSessions(ctx context.Context, id int64) ([]ReachMember, error) {
	rows, err := b.db.QueryContext(ctx, `SELECT DISTINCT s.id FROM deliveries d JOIN messages m ON m.id = d.message_id
		JOIN sessions s ON d.recipient_kind = 'session' AND d.recipient = s.id
		WHERE m.id = ? AND s.removed_at IS NULL AND d.delivered_at IS NULL AND d.cancelled_at IS NULL AND s.id <> m.from_session
		AND `+askedSQL+`
		ORDER BY s.id`, id)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var sid string
		if err := rows.Scan(&sid); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, sid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]ReachMember, 0, len(ids))
	for _, sid := range ids {
		s, err := b.Session(ctx, sid)
		if err != nil {
			return nil, err
		}
		out = append(out, ReachMember{ID: sid, Title: s.Display()})
	}
	return out, nil
}
