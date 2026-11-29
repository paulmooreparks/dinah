package services

import (
	"context"
	"errors"
	"testing"
)

type reviewFailingJoinOwner struct {
	failure       error
	closed, joins int
}

func (o *reviewFailingJoinOwner) CloseAdmission()                { o.closed++ }
func (o *reviewFailingJoinOwner) Shutdown(context.Context) error { o.joins++; return o.failure }

type reviewCountingParticipant struct{ calls int }

func (p *reviewCountingParticipant) Shutdown(context.Context) error { p.calls++; return nil }

func TestReviewPreparationJoinFailurePreservesParticipantAndCanRetry(t *testing.T) {
	owner := &reviewFailingJoinOwner{failure: context.DeadlineExceeded}
	participant := &reviewCountingParticipant{}
	w := &Window{preparationOwners: []PreparationOwner{owner}, participants: []Participant{participant}}
	if err := w.Shutdown(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("owner failure lost: %v", err)
	}
	if participant.calls != 0 {
		t.Fatalf("participant disposed %d time(s) while owner did not join", participant.calls)
	}
	owner.failure = nil
	if err := w.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if owner.joins != 2 || participant.calls != 1 {
		t.Fatalf("cleanup retry did not finish: joins=%d participant=%d", owner.joins, participant.calls)
	}
}

type blockingJoinOwner struct{ entered, release chan struct{} }

func (o *blockingJoinOwner) CloseAdmission() {}
func (o *blockingJoinOwner) Shutdown(ctx context.Context) error {
	close(o.entered)
	select {
	case <-o.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func TestConcurrentShutdownWaitsOrCancels(t *testing.T) {
	owner := &blockingJoinOwner{make(chan struct{}), make(chan struct{})}
	participant := &reviewCountingParticipant{}
	w := &Window{preparationOwners: []PreparationOwner{owner}, participants: []Participant{participant}}
	first := make(chan error, 1)
	go func() { first <- w.Shutdown(context.Background()) }()
	<-owner.entered
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("concurrent caller reported completion: %v", err)
	}
	second := make(chan error, 1)
	go func() { second <- w.Shutdown(context.Background()) }()
	select {
	case err := <-second:
		t.Fatalf("joined early: %v", err)
	default:
	}
	close(owner.release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if participant.calls != 1 {
		t.Fatal("participant disposed more than once")
	}
}
func TestConstructorCleanupFailureRetainsOwnerHandle(t *testing.T) {
	name := "prep-cleanup-retry"
	owner := &reviewFailingJoinOwner{failure: context.DeadlineExceeded}
	participant := &reviewCountingParticipant{}
	RegisterPreparationWindow(name, name, nil, func(PreparationPorts) (Service, Participant, error) {
		return nil, participant, errors.New("constructor failed")
	})
	t.Cleanup(func() {
		mu.Lock()
		delete(preparationWindowFactories, name)
		delete(windowPresentations, name)
		mu.Unlock()
	})
	w, err := NewWindowWithPreparation(nil, nil, func(string) (PreparationPorts, PreparationOwner, error) { return PreparationPorts{}, owner, nil })
	if w == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("cleanup ownership lost")
	}
	if participant.calls != 0 {
		t.Fatal("participant disposed before join")
	}
	if _, ok := w.Lookup(name); ok {
		t.Fatal("failed window callable")
	}
	owner.failure = nil
	if err = w.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if participant.calls != 1 || owner.closed != 1 {
		t.Fatal("retry did not finish owned cleanup")
	}
}
