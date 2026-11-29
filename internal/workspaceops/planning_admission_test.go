package workspaceops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"studio/internal/workspaces"
)

func TestPlanningRetainedBudgetRefusesWithoutEvicting(t *testing.T) {
	s, _, _ := serviceFixture(t)
	consumerA := NewPlanningBinding(context.Background(), s.Plan)
	consumerB := NewPlanningBinding(context.Background(), s.Plan)
	t.Cleanup(func() { _ = consumerA.Shutdown(context.Background()); _ = consumerB.Shutdown(context.Background()) })
	data := stockPackage(t, "invented bytes").Bytes()
	req := PlanRequest{Kind: "create", Target: "target"}
	first, err := consumerA.Port().PlanWorkspaceOperation(context.Background(), req, data)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := json.Marshal(first.Plan)
	weight := int64(len(data) + len(p))
	if s.retainedBytes != weight || s.reviewLimit != 512<<20 {
		t.Fatalf("retained package and plan bytes: %d, expected %d", s.retainedBytes, weight)
	}
	s.reviewLimit = weight
	_, err = consumerB.Port().PlanWorkspaceOperation(context.Background(), req, data)
	var problem *Problem
	if !errors.As(err, &problem) || problem.Code != "review_budget_exceeded" || len(s.reviews) != 1 {
		t.Fatalf("review refusal evicted or retained: %v, count %d", err, len(s.reviews))
	}
	old := s.reviews[first.Actions[0].Token]
	old.expires = time.Now().Add(-time.Second)
	s.reviews[first.Actions[0].Token] = old
	if _, err = s.Plan(context.Background(), req, data); err != nil {
		t.Fatalf("expiry did not release budget for equality: %v", err)
	}
	if len(s.reviews) != 1 || s.retainedBytes != weight {
		t.Fatal("expired bytes retained")
	}
}

func paddedPlanningPackage(t *testing.T, size int) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("template.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"format":"dinah-workspace-template","version":1,"id":"invented","revision":1,"title":"Invented"}`))
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, size)
	copy(data, b.Bytes()[:4])
	copy(data[len(data)-b.Len():], b.Bytes())
	return data
}

func TestPlanningLargeAdmissionBeforeObservation(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	t.Cleanup(finish)
	s := NewService(t.TempDir(), Ports{Observe: func(ctx context.Context, r PlanRequest, _ *workspaces.TemplatePackage) (Environment, error) {
		entered <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
			return Environment{}, ctx.Err()
		}
		return Environment{Target: r.Target, Root: "root", RootExists: true}, nil
	}})
	data := paddedPlanningPackage(t, (16<<20)+1)
	done := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.Plan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, data)
			done <- err
		}()
	}
	for range 2 {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("large plan did not start")
		}
	}
	third := make(chan error, 1)
	go func() {
		_, err := s.Plan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, data)
		third <- err
	}()
	var err error
	select {
	case err = <-third:
	case <-time.After(5 * time.Second):
		finish()
		t.Fatal("third large plan entered instead of refusing")
	}
	var problem *Problem
	if !errors.As(err, &problem) || problem.Code != "large_plan_busy" {
		t.Errorf("third large plan: %v", err)
	}
	finish()
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if s.largePlans != 0 {
		t.Fatal("large plan reservation leaked")
	}
}

func TestPlanningPortEncodedBoundaryAndNoReviewOnRefusal(t *testing.T) {
	s := NewService(t.TempDir(), Ports{Observe: func(_ context.Context, r PlanRequest, _ *workspaces.TemplatePackage) (Environment, error) {
		return Environment{Target: r.Target, Root: "root", RootExists: true}, nil
	}})
	b := NewPlanningBinding(context.Background(), s.Plan)
	t.Cleanup(func() { _ = b.Shutdown(context.Background()) })
	data := paddedPlanningPackage(t, workspaces.MaxTemplatePackageBytes+1)
	req := PlanRequest{Kind: "create", Target: "target"}
	_, err := b.Port().PlanWorkspaceOperation(context.Background(), req, data)
	var problem *Problem
	if !errors.As(err, &problem) || problem.Code != "encoded_package_limit" || len(s.reviews) != 0 {
		t.Fatalf("oversized port input retained: %v", err)
	}
	if _, err = b.Port().PlanWorkspaceOperation(context.Background(), req, paddedPlanningPackage(t, workspaces.MaxTemplatePackageBytes)); err != nil {
		t.Fatalf("port equality boundary: %v", err)
	}
	if len(s.reviews) != 1 {
		t.Fatal("equality did not retain exactly one review")
	}
}

func TestLargePlanCancellationReleasesSharedBindingSlots(t *testing.T) {
	entered := make(chan struct{}, 2)
	s := NewService(t.TempDir(), Ports{Observe: func(ctx context.Context, _ PlanRequest, _ *workspaces.TemplatePackage) (Environment, error) {
		entered <- struct{}{}
		<-ctx.Done()
		return Environment{}, ctx.Err()
	}})
	a := NewPlanningBinding(context.Background(), s.Plan)
	b := NewPlanningBinding(context.Background(), s.Plan)
	t.Cleanup(func() { _ = a.Shutdown(context.Background()); _ = b.Shutdown(context.Background()) })
	data := paddedPlanningPackage(t, (16<<20)+1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 2)
	for _, port := range []PlanningPort{a.Port(), b.Port()} {
		go func() {
			_, err := port.PlanWorkspaceOperation(ctx, PlanRequest{Kind: "create", Target: "target"}, data)
			done <- err
		}()
	}
	for range 2 {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			cancel()
			for range 2 {
				<-done
			}
			t.Fatal("large plans did not enter")
		}
	}
	third := make(chan error, 1)
	go func() {
		_, err := b.Port().PlanWorkspaceOperation(ctx, PlanRequest{Kind: "create", Target: "target"}, data)
		third <- err
	}()
	var err error
	select {
	case err = <-third:
	case <-time.After(5 * time.Second):
		cancel()
		<-third
		for range 2 {
			<-done
		}
		t.Fatal("third large plan bypassed shared admission")
	}
	var p *Problem
	if !errors.As(err, &p) || p.Code != "large_plan_busy" {
		t.Errorf("shared binding admission: %v", err)
	}
	cancel()
	for range 2 {
		if err = <-done; !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}
	if s.largePlans != 0 || s.activePlans != 0 || len(s.reviews) != 0 {
		t.Fatal("cancelled plans retained slots or reviews")
	}
}
