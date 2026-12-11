package bus

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func relayCounter(t *testing.T, b *Bus) int64 {
	t.Helper()
	n, err := b.ChangeCounter(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func assertRelayCounterChange(t *testing.T, b *Bus, before, change int64) {
	t.Helper()
	if after := relayCounter(t, b); after != before+change {
		t.Errorf("relay counter changed by %d, want %d (%d -> %d)", after-before, change, before, after)
	}
}

func TestRelayChecksPublishOnlyActualSettlement(t *testing.T) {
	ctx := context.Background()
	b, review, lead, docs, parser, _ := teamBus(t)
	for _, m := range []Session{docs, parser} {
		if _, err := b.SetLead(ctx, m.ID, lead.ID); err != nil {
			t.Fatal(err)
		}
	}
	assertCheck := func(check func() ([]int64, error), want ...int64) {
		t.Helper()
		before := relayCounter(t, b)
		got, err := check()
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("relay settlement got %v, want %v: %v", got, want, err)
		}
		delta := int64(0)
		if len(want) != 0 {
			delta = 1
		}
		assertRelayCounterChange(t, b, before, delta)
	}
	read := func() ([]int64, error) { return b.HandleReadRelays(ctx) }
	taken := func() ([]int64, error) { return b.HandleTakenRelays(ctx, nil) }
	assertCheck(read)
	assertCheck(taken)

	first := sendTo(t, b, docs, review.Name, "First invented relay.", "paul")
	second := sendTo(t, b, parser, review.Name, "Second invented relay.", "paul")
	assertCheck(read)
	assertCheck(taken)
	delivered, _, err := b.Deliver(ctx, lead.ID, DoorbellTurn)
	if err != nil || len(delivered) != 2 || delivered[0].ID != first.ID || delivered[1].ID != second.ID {
		t.Fatalf("ordered lead deliveries: %+v %v", delivered, err)
	}
	skipSecond := func() ([]int64, error) { return b.HandleTakenRelays(ctx, []int64{second.ID}) }
	assertCheck(skipSecond, first.ID)
	assertCheck(skipSecond)
	assertCheck(func() ([]int64, error) { return b.HandleTakenRelaysBy(ctx, docs.ID, nil) })
	if err := b.MarkRoomRead(ctx, review.Name); err != nil {
		t.Fatal(err)
	}
	assertCheck(read, second.ID)
	assertCheck(read)
	assertCheck(taken)
	for _, id := range []int64{first.ID, second.ID} {
		relay, ok, err := b.RelayOf(ctx, id)
		if err != nil || !ok || relay.State != RelayHandled {
			t.Fatalf("relay %d: %+v %v", id, relay, err)
		}
	}

	// A batch read by the person settles in message order, advances the
	// counter once, and leaves the lead's outstanding deliveries intact.
	third := sendTo(t, b, docs, review.Name, "Third invented relay.", "paul")
	fourth := sendTo(t, b, parser, review.Name, "Fourth invented relay.", "paul")
	if err := b.MarkRoomRead(ctx, review.Name); err != nil {
		t.Fatal(err)
	}
	assertCheck(read, third.ID, fourth.ID)
	assertCheck(read)
	delivered, _, err = b.Deliver(ctx, lead.ID, DoorbellTurn)
	if err != nil || len(delivered) != 2 || delivered[0].ID != third.ID || delivered[1].ID != fourth.ID {
		t.Fatalf("ordered deliveries after batch read: %+v %v", delivered, err)
	}
}

func TestRelayReadCheckConcurrentWithArrival(t *testing.T) {
	ctx := context.Background()
	b, review, lead, docs, _, _ := teamBus(t)
	if _, err := b.SetLead(ctx, docs.ID, lead.ID); err != nil {
		t.Fatal(err)
	}
	// The two handles share a store, as an external bus writer and the
	// desktop watcher do. Both operations begin at the same gate.
	writer, err := OpenAt(filepath.Join(b.dir, "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	type checked struct {
		ids []int64
		err error
	}
	type arrived struct {
		msg Message
		err error
	}
	var expected []int64
	emptyChecks := 0
	for n := 0; n < 12; n++ {
		beforeArrival := relayCounter(t, b)
		delayAck := n%2 == 0
		start := make(chan struct{})
		checkDone := make(chan checked, 1)
		sendDone := make(chan arrived, 1)
		go func() {
			<-start
			ids, err := b.HandleReadRelays(ctx)
			checkDone <- checked{ids, err}
		}()
		go func() {
			<-start
			msg, err := writer.SendMentioning(ctx, Sender{Session: &docs}, "#"+review.Name, fmt.Sprintf("Invented arrival %02d", n), nil, 0, []string{"paul"})
			if err == nil && !delayAck {
				err = writer.MarkRoomRead(ctx, review.Name)
			}
			sendDone <- arrived{msg, err}
		}()
		close(start)
		check, arrival := <-checkDone, <-sendDone
		if check.err != nil || arrival.err != nil {
			t.Fatalf("concurrent relay check=%v arrival=%v", check.err, arrival.err)
		}
		if len(check.ids) == 0 {
			emptyChecks++
		}
		if delayAck {
			// The producer's arrival and the empty check start together;
			// the person acknowledges only after both have returned. This
			// guarantees a genuinely empty check without assuming who won
			// the race for the immediate transaction.
			if len(check.ids) != 0 {
				t.Fatalf("unread relay was settled: %v", check.ids)
			}
			assertRelayCounterChange(t, b, beforeArrival, 1)
			if err := writer.MarkRoomRead(ctx, review.Name); err != nil {
				t.Fatal(err)
			}
		}
		// On the other iterations the first check may precede or follow
		// both the committed arrival and its acknowledgement. Settle
		// exactly what remains.
		remaining, err := b.HandleReadRelays(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if all := append(check.ids, remaining...); !slices.Equal(all, []int64{arrival.msg.ID}) {
			t.Fatalf("missing/duplicate concurrent settlement: %v, want %d", all, arrival.msg.ID)
		}
		expected = append(expected, arrival.msg.ID)
		// One real arrival, one acknowledgement and one relay settlement.
		assertRelayCounterChange(t, b, beforeArrival, 3)
		before := relayCounter(t, b)
		if ids, err := b.HandleReadRelays(ctx); err != nil || len(ids) != 0 {
			t.Fatalf("settled relay was returned again: %v %v", ids, err)
		}
		assertRelayCounterChange(t, b, before, 0)
	}
	t.Logf("Concurrent checks returned empty %d/%d times", emptyChecks, len(expected))
	// Settlement does not consume or reorder the legitimate lead deliveries.
	delivered, _, err := b.Deliver(ctx, lead.ID, DoorbellTurn)
	if err != nil {
		t.Fatal(err)
	}
	var actual []int64
	for _, m := range delivered {
		actual = append(actual, m.ID)
	}
	if !slices.Equal(actual, expected) {
		t.Fatalf("concurrent arrivals lost or reordered: %v, want %v", actual, expected)
	}
}
