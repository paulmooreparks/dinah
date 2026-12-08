package sessionhost

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"studio/internal/bus"
	"studio/internal/bushost"
)

// An opening that ends without opening the chat and without a reported
// failure is made again once ConnectPatience has passed, and the log says so;
// a sender whose message has waited WakeNoticeWait for the chat is told, once.
// On 7 December 2026 such an opening left a closed chat unopened for eight
// hours, until a newer message arrived, and nothing told its sender.
func TestASilentOpeningIsMadeAgainAndItsSenderIsTold(t *testing.T) {
	ctx := context.Background()
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	target, err := b.RegisterSession(ctx, "window-invented-target", t.TempDir(), "Invented Target")
	if err != nil {
		t.Fatal(err)
	}
	caller, err := b.RegisterSession(ctx, "window-invented-caller", t.TempDir(), "Invented Caller")
	if err != nil {
		t.Fatal(err)
	}
	m, err := b.Send(ctx, bus.Sender{Session: &caller}, target.Address(), "invented request", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var runtime Runtime
	now := time.Now()
	runtime.SetWindowsLocked(nil)
	runtime.QueueWarmLocked(nil)
	var connected, lines []string
	owner := NewBusChats(&mu, &runtime, BusChatsHost{
		EndClosed: func() {}, HoldingTurns: func() error { return nil },
		ChatOfBus: func(id string) string {
			if id == target.ID {
				return "target-chat"
			}
			return ""
		},
		SavedBusIdentity: func(chat string) string {
			if chat == "target-chat" {
				return target.ID
			}
			return ""
		},
		HiddenLocked: func(string) bool { return false }, Clock: func() time.Time { return now },
		// The page is asked to open the chat and never does, and nothing
		// reports a failure: the opening ends silently.
		Emit: func(event string, value any) {
			if event == "chat:connect" {
				connected = append(connected, value.(map[string]any)["sessionId"].(string))
			}
		},
		Log: func(level, format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) },
	})
	key := fmt.Sprintf("wake-unopened:%s:%s:%d", target.ID, caller.ID, m.ID)
	pass := func(at time.Duration) {
		now = now.Add(at)
		owner.ConnectWaking(ctx, b)
	}
	pass(0)
	if len(connected) != 1 {
		t.Fatalf("the closed chat was not asked to open: %v", connected)
	}
	pass(time.Minute)
	if len(connected) != 1 {
		t.Fatalf("an opening still running was made again: %v", connected)
	}
	pass(bushost.ConnectPatience)
	if len(connected) != 2 {
		t.Fatalf("an opening that ended silently was not made again after %v: %v", bushost.ConnectPatience, connected)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "target-chat still has a message asking it to answer after 1 opening(s)") {
		t.Fatalf("the log does not say the chat is opened again:\n%s", strings.Join(lines, "\n"))
	}
	if queued, err := b.ResultQueued(ctx, key); err != nil || queued {
		t.Fatalf("the sender was told before %v: %v %v", WakeNoticeWait, queued, err)
	}
	pass(WakeNoticeWait)
	if queued, err := b.ResultQueued(ctx, key); err != nil || !queued {
		t.Fatalf("the sender was not told after %v: %v %v", WakeNoticeWait, queued, err)
	}
	pass(2 * time.Minute)
	if n, _, err := b.Doorbell(ctx, caller.ID); err != nil || n != 1 {
		t.Fatalf("the sender was told %d times: %v", n, err)
	}
}
