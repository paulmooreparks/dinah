package sessionhost

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"studio/internal/bus"
)

// Every reason the wake pass leaves a chat with a waiting message unopened
// reaches a log kept at the "problems" level, which keeps warnings and drops
// information: the pass held for a restart, a bus address that is no chat of
// this window, and a chat it declines. On 8 December 2026 a closed chat stayed
// unopened for over two hours and the window's log said nothing, because
// those lines were written as information and the person's log keeps only
// problems.
func TestEveryReasonAWaitingChatStaysClosedIsAWarning(t *testing.T) {
	ctx := context.Background()
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	known, err := b.RegisterSession(ctx, "window-invented-known", t.TempDir(), "Invented Known")
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := b.RegisterSession(ctx, "window-invented-stranger", t.TempDir(), "Invented Stranger")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []bus.Session{known, stranger} {
		if _, err := b.Send(ctx, bus.Sender{}, s.Address(), "invented request", nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	var runtime Runtime
	now := time.Now()
	runtime.SetWindowsLocked(nil)
	runtime.QueueWarmLocked(nil)
	var holding error = errors.New("the window waits to restart")
	var warnings []string
	owner := NewBusChats(&mu, &runtime, BusChatsHost{
		EndClosed: func() {}, HoldingTurns: func() error { return holding },
		ChatOfBus: func(id string) string {
			if id == known.ID {
				return "known-chat"
			}
			return ""
		},
		// The chat is hidden, so the pass declines it.
		HiddenLocked: func(chat string) bool { return chat == "known-chat" }, Clock: func() time.Time { return now },
		Emit: func(string, any) {},
		Log: func(level, format string, args ...any) {
			if level == "warn" || level == "error" {
				warnings = append(warnings, fmt.Sprintf(format, args...))
			}
		},
	})
	pass := func(at time.Duration) {
		now = now.Add(at)
		owner.ConnectWaking(ctx, b)
	}
	has := func(part string) bool { return strings.Contains(strings.Join(warnings, "\n"), part) }

	pass(0)
	pass(30 * time.Second)
	if len(warnings) != 0 {
		t.Fatalf("a hold shorter than %v was written as a problem: %v", WakeSkipWait, warnings)
	}
	pass(31 * time.Second)
	if !has("the wake pass has opened no chat for 1m1s: the window waits to restart") {
		t.Fatalf("a hold of the whole wake pass is not a warning:\n%s", strings.Join(warnings, "\n"))
	}
	holding = nil
	pass(time.Second)
	if !has("the wake pass opens chats again after 1m2s") {
		t.Fatalf("the end of the hold is not written:\n%s", strings.Join(warnings, "\n"))
	}
	pass(0)
	pass(WakeSkipWait)
	if !has(stranger.ID + " has a message asking it to answer and was not woken for 1m0s: its bus address is no chat of this window") {
		t.Fatalf("a waiting address that is no chat is not a warning:\n%s", strings.Join(warnings, "\n"))
	}
	if !has("known-chat has a message asking it to answer and was not woken for 1m0s: the chat is hidden") {
		t.Fatalf("a declined chat is not a warning:\n%s", strings.Join(warnings, "\n"))
	}
	before := len(warnings)
	pass(WakeSkipWait)
	if len(warnings) != before {
		t.Fatalf("a reason was written twice: %v", warnings[before:])
	}
}
