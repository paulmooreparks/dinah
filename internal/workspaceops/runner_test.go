package workspaceops

import (
	"context"
	"errors"
	"testing"

	"studio/internal/workspaces"
)

func confirmedRun(t *testing.T, j Journal) (Record, Plan) {
	t.Helper()
	p := Plan{Digest: "confirmed", Items: []PlannedItem{{ID: "first", Kind: "file", Key: "one.txt", Action: "create"}, {ID: "second", Kind: "file", Key: "two.txt", Action: "create"}}}
	p.Digest, _ = planDigest(p)
	r, err := j.Begin(Record{ID: "operation", Kind: "create", Target: "target", PlanDigest: p.Digest, Plans: []Confirmation{{Digest: p.Digest, Receipt: "person-page-receipt"}}, Items: []Item{{ID: "first", Kind: "file", Key: "one.txt", State: "pending"}, {ID: "second", Kind: "file", Key: "two.txt", State: "pending"}}})
	if err != nil {
		t.Fatal(err)
	}
	return r, p
}

func TestRunnerRecordsIntentBeforeApplyAndStopsBeforeNextItem(t *testing.T) {
	j := Journal{Dir: t.TempDir()}
	r, p := confirmedRun(t, j)
	entered, release := make(chan struct{}), make(chan struct{})
	calls := 0
	runner := Runner{Journal: j, Apply: func(ctx context.Context, r Record, item PlannedItem, pkg *workspaces.TemplatePackage) (StepResult, error) {
		calls++
		stored, err := j.Read(r.ID)
		if err != nil {
			return StepResult{}, err
		}
		if stored.Items[0].State != "running" {
			return StepResult{}, errors.New("native work preceded durable intent")
		}
		close(entered)
		<-release
		return StepResult{State: "succeeded", Resource: "one.txt"}, nil
	}}
	done := make(chan error, 1)
	go func() { _, err := runner.Run(context.Background(), r.ID, p, nil); done <- err }()
	<-entered
	current, err := j.Read(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = j.Change(r.ID, current.Rev, func(r *Record) error { r.State = "stopping"; return nil }); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	stopped, err := j.Read(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.State != "stopped" || calls != 1 || stopped.Items[0].State != "succeeded" || stopped.Items[1].State != "pending" {
		t.Fatalf("stop report: %+v; calls=%d", stopped, calls)
	}
}

func TestRunnerDoesNotRetryAnUnknownEffectOrRunWithoutConfirmation(t *testing.T) {
	j := Journal{Dir: t.TempDir()}
	r, p := confirmedRun(t, j)
	calls := 0
	runner := Runner{Journal: j, Apply: func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error) {
		calls++
		return StepResult{}, errors.New("lost outcome")
	}}
	failed, err := runner.Run(context.Background(), r.ID, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if failed.State != "needs-attention" || failed.Items[0].State != "unknown" {
		t.Fatalf("unknown outcome: %+v", failed)
	}
	if _, err = runner.Run(context.Background(), r.ID, p, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("unknown effect retried")
	}
	if _, err = j.Change(r.ID, failed.Rev, func(r *Record) error { r.Plans = nil; r.State = "running"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err = runner.Run(context.Background(), r.ID, p, nil); err == nil {
		t.Fatal("unconfirmed record executed")
	}
}
