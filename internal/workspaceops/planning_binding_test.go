package workspaceops

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPlanningBindingCancelsAndJoinsWithoutCallerAuthority(t *testing.T) {
	type authority struct{}
	entered := make(chan struct{})
	finished := make(chan struct{})
	b := NewPlanningBinding(context.Background(), func(ctx context.Context, _ PlanRequest, _ []byte) (Review, error) {
		if ctx.Value(authority{}) != nil {
			t.Error("caller values crossed trusted boundary")
		}
		close(entered)
		<-ctx.Done()
		close(finished)
		return Review{}, ctx.Err()
	})
	done := make(chan error, 1)
	go func() {
		_, err := b.Port().PlanWorkspaceOperation(context.WithValue(context.Background(), authority{}, true), PlanRequest{}, nil)
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("planning did not enter")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := b.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	default:
		t.Fatal("shutdown returned before planning completed")
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := b.Port().PlanWorkspaceOperation(context.Background(), PlanRequest{}, nil); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("closed admission: %v", err)
	}
}

func TestPlanningBindingCallerCancellationAndFailureReleaseAdmission(t *testing.T) {
	b := NewPlanningBinding(context.Background(), func(ctx context.Context, _ PlanRequest, _ []byte) (Review, error) {
		<-ctx.Done()
		return Review{}, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.Port().PlanWorkspaceOperation(ctx, PlanRequest{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := b.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
