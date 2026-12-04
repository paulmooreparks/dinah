package foundation

import (
	"context"
	"testing"
	"time"
)

func TestDisplayWorkerResumesCommittedBatchesAndJoins(t *testing.T) {
	s, c := newTestStore(t)
	for i := 0; i < 33; i++ {
		appendDisplayFixture(t, s, c.ID, "agent", "Invented readable reply", nil)
	}
	enableTestDisplay(t, s)
	ctx, cancel := context.WithCancel(t.Context())
	committed := make(chan struct{}, 1)
	stop, err := s.StartDisplayProjection(ctx, func(string) {
		cancel()
		select {
		case committed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-committed:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not commit its first bounded batch")
	}
	stop()
	var through int64
	if err = s.db.QueryRow(`SELECT through_seq FROM display_state WHERE chat_id=?`, c.ID).Scan(&through); err != nil || through != 8 {
		t.Fatal("worker did not stop at its committed boundary", through, err)
	}
	root := s.root
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	resumed, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	done := make(chan struct{}, 1)
	join, err := resumed.StartDisplayProjection(t.Context(), func(string) {
		var n int64
		if resumed.db.QueryRow(`SELECT through_seq FROM display_state WHERE chat_id=?`, c.ID).Scan(&n) == nil && n == 33 {
			select {
			case done <- struct{}{}:
			default:
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not resume the contiguous checkpoint")
	}
	join()
	page, err := resumed.ReadDisplayItems(t.Context(), c.ID, 33, 0, 64)
	if err != nil || !page.Complete || len(page.Items) != 33 {
		t.Fatal(page, err)
	}
}
