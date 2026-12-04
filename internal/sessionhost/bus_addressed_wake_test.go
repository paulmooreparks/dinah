package sessionhost

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"studio/internal/bus"
)

func TestAddressedWakeCapacityRetriesWithoutNewBusMessage(t *testing.T) {
	ctx := context.Background()
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	target, err := b.RegisterSession(ctx, "window-capacity-target", t.TempDir(), "Capacity target")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Send(ctx, bus.Sender{}, target.Address(), "invented explicit request", nil, 0); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var runtime Runtime
	now := time.Now()
	holder := NewConversation(Identity{ID: "holder", Cwd: t.TempDir()}, InitialActivity{Open: true, Working: true}, false, false)
	holder.ConnectedBackground(now)
	runtime.PutConversationLocked(holder.ID(), holder)
	runtime.SetWindowsLocked(nil)
	runtime.QueueWarmLocked(nil)
	var connected []string
	owner := NewBusChats(&mu, &runtime, BusChatsHost{
		BackgroundLimitLocked: func() int { return 1 }, EndClosed: func() {}, HoldingTurns: func() error { return nil },
		ChatOfBus: func(id string) string {
			if id == target.ID {
				return "target-chat"
			}
			return ""
		}, HiddenLocked: func(string) bool { return false }, Clock: func() time.Time { return now },
		Emit: func(event string, value any) {
			if event == "chat:connect" {
				connected = append(connected, value.(map[string]any)["sessionId"].(string))
			}
		}, Log: func(string, string, ...any) {},
	})
	owner.ConnectWaking(ctx, b)
	if len(connected) != 0 || !owner.WaitingForPlace("target-chat") {
		t.Fatal("occupied capacity lost its queue", connected)
	}
	before, err := b.ChangeCounter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	runtime.RemoveConversationLocked(holder.ID())
	mu.Unlock()
	owner.ConnectWaking(ctx, b)
	after, err := b.ChangeCounter(ctx)
	if err != nil || after != before {
		t.Fatal("retry required another bus mutation", before, after, err)
	}
	if len(connected) != 1 || connected[0] != "target-chat" || owner.WaitingForPlace("target-chat") {
		t.Fatal("free slot did not admit queued action", connected)
	}
	owner.ConnectWaking(ctx, b)
	if len(connected) != 1 {
		t.Fatal("unchanged pending request connected twice", connected)
	}
	if n, _, err := b.Doorbell(ctx, target.ID); err != nil || n != 1 {
		t.Fatal("admission consumed the action before delivery", n, err)
	}
}

func TestAddressedWakePassiveNoticeDoesNotClaimOrSteer(t *testing.T) {
	for _, working := range []bool{false, true} {
		t.Run(map[bool]string{false: "idle", true: "busy"}[working], func(t *testing.T) {
			ctx := context.Background()
			b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			target, err := b.RegisterSession(ctx, "window-target", t.TempDir(), "Target")
			if err != nil {
				t.Fatal(err)
			}
			g, err := b.CreateGroup(ctx, bus.Sender{}, "Invented passive group", []string{target.ID})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = b.Send(ctx, bus.Sender{}, "#"+g.Name, "invented passive context", nil, 0); err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var runtime Runtime
			chat := NewConversation(Identity{ID: "target-chat"}, InitialActivity{Open: true, Working: working}, false, false)
			chat.JoinBus(target.ID)
			owner := NewBusChats(&mu, &runtime, BusChatsHost{HoldingTurns: func() error { return nil }, CanSteer: func(string, []Attachment) bool { t.Error("notice attempted steering"); return true }})
			owner.Ring(ctx, b, chat)
			if chat.Working() != working {
				t.Fatal("notice changed work admission")
			}
			messages, _, err := b.Deliver(ctx, target.ID, "UserPromptSubmit")
			if err != nil || len(messages) != 1 || !messages[0].Notice {
				t.Fatal("notice was consumed without an independent turn", messages, err)
			}
		})
	}
}

func TestAddressedWakeQueuedAdmissionRechecksHoldsAndOpenState(t *testing.T) {
	for _, restriction := range []string{"hidden", "held", "opened"} {
		t.Run(restriction, func(t *testing.T) {
			ctx := context.Background()
			b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			target, err := b.RegisterSession(ctx, "window-queued-target", t.TempDir(), "Queued target")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = b.Send(ctx, bus.Sender{}, target.Address(), "invented queued action", nil, 0); err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var runtime Runtime
			now := time.Now()
			holder := NewConversation(Identity{ID: "holder"}, InitialActivity{Open: true, Working: true}, false, false)
			holder.ConnectedBackground(now)
			runtime.PutConversationLocked(holder.ID(), holder)
			runtime.SetWindowsLocked(nil)
			runtime.QueueWarmLocked(nil)
			hidden, held := false, false
			connects := 0
			owner := NewBusChats(&mu, &runtime, BusChatsHost{
				BackgroundLimitLocked: func() int { return 1 }, EndClosed: func() {}, HoldingTurns: func() error { return nil },
				ChatOfBus: func(id string) string {
					if id == target.ID {
						return "target"
					}
					return ""
				}, HiddenLocked: func(string) bool { return hidden }, DeliveryHeld: func(string, string) bool { return held }, Clock: func() time.Time { return now },
				Emit: func(event string, _ any) {
					if event == "chat:connect" {
						connects++
					}
				}, Log: func(string, string, ...any) {},
			})
			owner.ConnectWaking(ctx, b)
			if !owner.WaitingForPlace("target") {
				t.Fatal("action did not queue")
			}
			switch restriction {
			case "hidden":
				hidden = true
			case "held":
				held = true
			case "opened":
				runtime.PutConversationLocked("target", NewConversation(Identity{ID: "target"}, InitialActivity{Open: true}, false, false))
			}
			runtime.RemoveConversationLocked(holder.ID())
			owner.ConnectWaking(ctx, b)
			if connects != 0 {
				t.Fatal("queued admission ignored changed eligibility", restriction)
			}
			if restriction == "opened" {
				if _, _, err = b.Deliver(ctx, target.ID, "UserPromptSubmit"); err != nil {
					t.Fatal(err)
				}
				runtime.RemoveConversationLocked("target")
				owner.ConnectWaking(ctx, b)
				if connects != 0 {
					t.Fatal("consumed action reconnected a closed chat")
				}
			} else {
				hidden, held = false, false
				owner.ConnectWaking(ctx, b)
				if connects != 1 {
					t.Fatal("restoring eligibility lost the queued action", restriction)
				}
			}
		})
	}
}
