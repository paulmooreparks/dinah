package main

import (
	"context"
	"testing"
	"time"

	"studio/internal/bus"
)

// Use the real App wiring: a watcher publication invokes noticeMentions,
// including relay settlement. An empty pass must not publish another change.
func TestBusWatcherQuiescesAfterEmptyRelayChecks(t *testing.T) {
	a, _ := providerTestApp(t)
	a.settings.HostNotificationsOff = true
	changes := make(chan any, 16)
	a.sink = func(name string, data any) {
		if name == "bus:changed" {
			changes <- data
		}
	}
	host := a.busHost()
	// Establish the isolated bus before starting the observation clock.
	if _, err := host.Bus(); err != nil {
		t.Fatal(err)
	}
	host.StartWatcher(context.Background())
	defer host.StopWatcher()
	next := func() bus.ViewChangeSet {
		t.Helper()
		select {
		case event := <-changes:
			c, ok := event.(bus.ViewChangeSet)
			if !ok {
				t.Fatalf("expected scoped watcher event, got %T", event)
			}
			return c
		case <-time.After(5 * time.Second):
			t.Fatal("the real watcher did not publish the expected change")
			return bus.ViewChangeSet{}
		}
	}
	quiet := func() {
		t.Helper()
		select {
		case event := <-changes:
			t.Fatalf("empty relay checks republished: %+v", event)
		case <-time.After(2200 * time.Millisecond):
		}
	}
	initial := next()
	if !initial.Full {
		t.Fatalf("initial snapshot was not full: %+v", initial)
	}
	quiet()
	// A genuine change must still reach the page and then settle again.
	if err := host.With(func(b *bus.Bus) error { return b.SetPersonName("Invented person") }); err != nil {
		t.Fatal(err)
	}
	changed := next()
	if changed.Identity <= initial.Identity || changed.Revision <= initial.Revision {
		t.Fatalf("real identity change was lost: %+v -> %+v", initial, changed)
	}
	quiet()

	// The legacy counter is still necessary for ordinary arrivals and
	// acknowledgements, including changes without new structural scopes.
	var sent bus.Message
	if err := host.With(func(b *bus.Bus) error {
		ctx := context.Background()
		sender, err := b.RegisterSession(ctx, "window-invented-sender", t.TempDir(), "Invented sender")
		if err != nil {
			return err
		}
		sent, err = b.Send(ctx, bus.Sender{Session: &sender}, "paul", "Invented unread arrival.", nil, 0)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	arrival := next()
	if arrival.Counter <= changed.Counter {
		t.Fatalf("real arrival did not advance the legacy counter: %+v", arrival)
	}
	view, err := a.BusOverview()
	if err != nil || len(view.Inbox) != 1 || view.Inbox[0].ID != sent.ID || view.Unread != 1 {
		t.Fatalf("actual arrived message missing from overview: %+v %v", view.Inbox, err)
	}
	quiet()
	if err := a.MarkBusInboxRead(); err != nil {
		t.Fatal(err)
	}
	acknowledged := next()
	if acknowledged.Counter <= arrival.Counter {
		t.Fatalf("real acknowledgement did not advance the legacy counter: %+v", acknowledged)
	}
	view, err = a.BusOverview()
	if err != nil || view.Unread != 0 || len(view.Inbox) != 0 {
		t.Fatalf("acknowledged message remained unread: %+v %v", view.Inbox, err)
	}
	quiet()
}
