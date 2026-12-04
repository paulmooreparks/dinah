package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestFoundationDisplayRefreshUsesNumberedReplay(t *testing.T) {
	a := &App{}
	t.Cleanup(a.closeChatStates)
	s := newSessionState(&sessionSeed{ID: "invented-mounted"})
	a.runtime.PutConversationLocked(s.ID(), s)
	a.runtime.SetWindowsLocked([]string{s.ID(), "invented-closed-view"})
	gen, _ := s.StreamPosition()
	var emitted []map[string]any
	a.sink = func(name string, value any) {
		if name != sessionhost.EventUpdate {
			return
		}
		a.mu.Lock()
		a.mu.Unlock()
		emitted = append(emitted, value.(map[string]any))
	}
	a.emitFoundationDisplayRefresh(s.ID())
	a.emitFoundationDisplayRefresh(s.ID())
	if len(emitted) != 2 || emitted[0]["n"] != uint64(1) || emitted[1]["n"] != uint64(2) || emitted[1]["gen"] != gen {
		t.Fatalf("refreshes are not numbered: %+v", emitted)
	}
	replay := a.ChatEvents(s.ID(), gen, 0)
	if len(replay.Events) != 2 || replay.Head != 2 || replay.Events[1].Name != sessionhost.EventUpdate {
		t.Fatalf("refreshes are missing from replay: %+v", replay)
	}
	a.runtime.SetWindowsLocked([]string{"invented-closed-view"})
	a.emitFoundationDisplayRefresh(s.ID())
	if len(emitted) != 2 {
		t.Fatal("unmounted owner received a refresh")
	}
	a.emitFoundationDisplayRefresh("invented-closed-view")
	if len(emitted) != 3 || emitted[2]["n"] != nil || a.session("invented-closed-view") != nil {
		t.Fatal("closed mounted view did not retain canonical unnumbered delivery")
	}
}

func TestFoundationDisplayRefreshPagesMountedOwnersAndJoins(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	refreshed := make(chan string, 8)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	enqueue, stop := startDisplayRefreshQueue(ctx, func(ctx context.Context, source, after string, limit int) (foundation.HistoryOwnerPage, error) {
		if source != "hidden-source" || limit != 100 {
			t.Error("invalid owner page request")
		}
		if calls.Add(1) == 1 {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return foundation.HistoryOwnerPage{}, ctx.Err()
			}
		}
		if after == "" {
			owners := []string{}
			for i := 0; i < 100; i++ {
				owners = append(owners, fmt.Sprintf("owner-%03d", i))
			}
			return foundation.HistoryOwnerPage{Owners: owners, After: "owner-099", HasMore: true}, nil
		}
		return foundation.HistoryOwnerPage{Owners: []string{"owner-100"}, After: "owner-100"}, nil
	}, func(id string) bool { return id == "owner-000" || id == "owner-100" }, func(id string) { refreshed <- id })
	defer stop()
	enqueue("hidden-source")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("owner lookup did not start")
	}
	for i := 0; i < 100; i++ {
		enqueue("hidden-source")
	}
	close(release)
	for i := 0; i < 4; i++ {
		select {
		case id := <-refreshed:
			if id != "owner-000" && id != "owner-100" {
				t.Fatal("unmounted owner refreshed", id)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("paged owner refresh missing")
		}
	}
	stop()
	if calls.Load() != 4 {
		t.Fatal("coalescing repeated owner traversals", calls.Load())
	}
	enqueue("after-stop")
	if calls.Load() != 4 {
		t.Fatal("stopped queue performed another lookup")
	}
}

func TestFoundationDisplayRefreshCancellationReleasesProducer(t *testing.T) {
	started := make(chan struct{})
	enqueue, stop := startDisplayRefreshQueue(t.Context(), func(ctx context.Context, _, _ string, _ int) (foundation.HistoryOwnerPage, error) {
		close(started)
		<-ctx.Done()
		return foundation.HistoryOwnerPage{}, ctx.Err()
	}, func(string) bool { return true }, func(string) { t.Error("cancelled lookup refreshed a view") })
	enqueue("source-0")
	<-started
	for i := 1; i < displayRefreshSourceLimit; i++ {
		enqueue(fmt.Sprint("source-", i))
	}
	done := make(chan struct{})
	go func() { enqueue("overflow-source"); close(done) }()
	stop()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("bounded queue producer did not cancel")
	}
}
