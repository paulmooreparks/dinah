package main

import (
	"context"
	"strings"
	"testing"

	"studio/internal/bus"
)

// A chat the window still holds, closed but not parked, that a message waits
// for is opened back onto the bus and takes the message. On 8 December 2026
// two such chats held messages for over two hours: each opening for them
// reported success and returned the chat as it was, closed and off the bus,
// because opening a held chat only unparked it.
func TestAHeldClosedChatIsOpenedBackOntoTheBusForItsMessage(t *testing.T) {
	a, c := providerTestApp(t)
	r := watchConnects(a)
	busID, _ := closedChat(t, a, "codex:held", "Held Chat")
	a.ChatWindows(nil)
	wakeRound(t, a)
	openAsAsked(t, a, r.take())
	ring(t, a)
	waitTurn(t, r.turns)
	// The chat is closed under the window without being parked or let go,
	// and so leaves the bus.
	a.session("codex:held").Close()
	ring(t, a)
	if st := a.session("codex:held").State(); st.BusID != "" || st.Parked {
		t.Fatalf("the chat is not held closed and off the bus: %+v", st)
	}
	err := a.busHost().With(func(b *bus.Bus) error {
		me, err := b.Session(context.Background(), busID)
		if err != nil {
			return err
		}
		_, err = b.Send(context.Background(), bus.Sender{}, me.Address(), "Another question", nil, 0)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	wakeRound(t, a)
	asked := r.take()
	if len(asked) != 1 || asked[0]["sessionId"] != "codex:held" {
		t.Fatalf("the held chat was not asked to open: %v", asked)
	}
	openAsAsked(t, a, asked)
	st := a.session("codex:held").State()
	if !st.Open || st.BusID == "" {
		t.Fatalf("the chat was opened for its message but is not open on the bus: open=%v parked=%v bus=%q", st.Open, st.Parked, st.BusID)
	}
	ring(t, a)
	waitTurn(t, r.turns)
	if got := prompts(c); len(got) != 2 || !strings.Contains(got[1], "Another question") {
		t.Fatalf("the waiting message was not delivered: %q", got)
	}
	if n := waiting(t, a, busID); n != 0 {
		t.Fatalf("%d messages still wait", n)
	}
}
