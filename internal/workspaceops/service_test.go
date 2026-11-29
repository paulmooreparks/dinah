package workspaceops

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/workspaces"
)

func TestOperationWireRepresentationKeepsContractFieldsAtTopLevel(t *testing.T) {
	b, err := json.Marshal(View{Record: Record{ID: "example", State: "running"}, Actions: []Action{}, Summary: Summary{NotDone: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "state", "actions", "summary"} {
		if fields[key] == nil {
			t.Errorf("missing top-level %s", key)
		}
	}
	if fields["operation"] != nil {
		t.Fatal("operation fields hidden in a nested envelope")
	}
	b, err = json.Marshal(Review{Plan: Plan{Digest: "example"}, Actions: []Action{}})
	if err != nil {
		t.Fatal(err)
	}
	fields = nil
	_ = json.Unmarshal(b, &fields)
	if fields["digest"] == nil {
		t.Fatal("plan digest hidden in a nested envelope")
	}
}

func serviceFixture(t *testing.T) (*Service, *bool, string) {
	t.Helper()
	root := t.TempDir()
	allowed := false
	s := NewService(filepath.Join(t.TempDir(), "operations"), Ports{
		Observe: func(ctx context.Context, req PlanRequest, pkg *workspaces.TemplatePackage) (Environment, error) {
			files, err := ObserveFiles(ctx, root, true, pkg)
			return Environment{Target: req.Target, Root: root, RootExists: true, Files: files}, err
		},
		Authorize: func(context.Context, Plan) (string, error) {
			if !allowed {
				return "", ErrNotAuthorized
			}
			return "trusted-page-receipt", nil
		},
		Apply: func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error) {
			return StepResult{State: "succeeded", Workspace: "workspace", Resource: "workspace"}, nil
		},
	})
	return s, &allowed, root
}

func TestServiceNeedsPersonAuthorityAndFreshDiskBeforeAnyWrite(t *testing.T) {
	s, allowed, root := serviceFixture(t)
	pkg := stockPackage(t, "incoming")
	review, err := s.Plan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, pkg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Begin(context.Background(), "operation", review.Plan.Digest, review.Actions[0].Token); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("no person authority: %v", err)
	}
	if _, err = os.Stat(s.journal.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unconfirmed planning wrote state: %v", err)
	}
	*allowed = true
	if err = os.WriteFile(filepath.Join(root, "notes.txt"), []byte("later person's file"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Begin(context.Background(), "operation", review.Plan.Digest, review.Actions[0].Token); !errors.Is(err, ErrStale) {
		t.Fatalf("changed destination approved: %v", err)
	}
	if _, err = os.Stat(filepath.Join(s.journal.Dir, "operation.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale approval made an intent")
	}
}

func TestServiceFinishesConfirmedLocalWorkAndReadsItAfterRestart(t *testing.T) {
	s, allowed, root := serviceFixture(t)
	*allowed = true
	pkg := stockPackage(t, "incoming")
	review, err := s.Plan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, pkg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	// The returned representation must not mutate the review cached by the host.
	review.Plan.Items[1].Key = "other.txt"
	view, err := s.Begin(context.Background(), "operation", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	if view.Record.State != "finished" {
		t.Fatalf("operation: %+v", view)
	}
	b, err := os.ReadFile(filepath.Join(root, "notes.txt"))
	if err != nil || string(b) != "incoming" {
		t.Fatalf("stock bytes: %q %v", b, err)
	}
	restarted := NewService(s.journal.Dir, Ports{})
	stored, err := restarted.Read("operation")
	if err != nil || stored.Record.State != "finished" {
		t.Fatalf("restart read: %+v %v", stored, err)
	}
	if _, err = restarted.load(review.Plan.Digest); err != nil {
		t.Fatalf("restart plan: %v", err)
	}
	again, err := restarted.Begin(context.Background(), "operation", review.Plan.Digest, "no-longer-cached")
	if err != nil || again.Record.Rev != stored.Record.Rev {
		t.Fatalf("idempotent begin: %+v %v", again, err)
	}
}

func TestServiceResumeRecoversALostFileReceiptWithoutRepeatingWrites(t *testing.T) {
	s, allowed, _ := serviceFixture(t)
	*allowed = true
	pkg := stockPackage(t, "incoming")
	req := PlanRequest{Kind: "create", Target: "target"}
	review, err := s.Plan(context.Background(), req, pkg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	finished, err := s.Begin(context.Background(), "operation", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	// Model shutdown after the file effect but before its receipt was durable.
	_, err = s.journal.Change("operation", finished.Record.Rev, func(r *Record) error {
		r.State = "running"
		r.Items[1].State = "running"
		r.Items[1].Resource = ""
		r.Finished = nil
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ports := s.ports
	ports.Apply = func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error) {
		t.Error("a completed workspace step was repeated")
		return StepResult{}, errors.New("unexpected dispatch")
	}
	restarted := NewService(s.journal.Dir, ports)
	view, err := restarted.Read("operation")
	if err != nil {
		t.Fatal(err)
	}
	resumeOffered := false
	for _, a := range view.Actions {
		resumeOffered = resumeOffered || a.Kind == "resume"
	}
	if !resumeOffered {
		t.Fatal("orphan operation offers no recovery")
	}
	req.Operation = "operation"
	remaining, err := restarted.Plan(context.Background(), req, pkg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := restarted.Resume(context.Background(), "operation", remaining.Plan.Digest, remaining.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Record.State != "finished" || resumed.Record.Items[1].State != "succeeded" || len(resumed.Record.Plans) != 2 {
		t.Fatalf("recovered operation: %+v", resumed)
	}
	again, err := restarted.Resume(context.Background(), "operation", remaining.Digest, "lost-response-token")
	if err != nil || again.Rev != resumed.Rev {
		t.Fatalf("repeated Resume: %+v %v", again, err)
	}
	if _, err := restarted.Resume(context.Background(), "operation", "another-digest", "invalid"); !errors.Is(err, ErrStale) {
		t.Fatalf("unrelated Resume digest: %v", err)
	}
}

func TestServiceResumeKeepsARecoveredWorkspaceIdentity(t *testing.T) {
	s, allowed, _ := serviceFixture(t)
	*allowed = true
	pkg := stockPackage(t, "incoming")
	req := PlanRequest{Kind: "create", Target: "target"}
	review, err := s.Plan(context.Background(), req, pkg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	finished, err := s.Begin(context.Background(), "operation", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.journal.Change("operation", finished.Record.Rev, func(r *Record) error {
		r.State = "running"
		r.Workspace = ""
		r.Items[0].State = "running"
		r.Finished = nil
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ports := s.ports
	ports.Reconcile = func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error) {
		return StepResult{State: "succeeded", Workspace: "workspace", Resource: "workspace"}, nil
	}
	restarted := NewService(s.journal.Dir, ports)
	req.Operation = "operation"
	remaining, err := restarted.Plan(context.Background(), req, pkg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := restarted.Resume(context.Background(), "operation", remaining.Plan.Digest, remaining.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Record.Workspace != "workspace" {
		t.Fatalf("recovered workspace identity lost: %+v", resumed)
	}
}

func TestOperationRefusalsExposeStableCodes(t *testing.T) {
	for _, err := range []error{ErrBusy, ErrStale, ErrReused, ErrNotAuthorized} {
		var problem *Problem
		if !errors.As(PublicError(err), &problem) || problem.Code == "" {
			t.Fatalf("unclassified refusal: %v", err)
		}
	}
	s, _, _ := serviceFixture(t)
	_, err := s.Plan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, []byte(`{}`))
	var problem *Problem
	if !errors.As(err, &problem) || problem.Code != "invalid_package" {
		t.Fatalf("invalid package refusal: %v", err)
	}
}
