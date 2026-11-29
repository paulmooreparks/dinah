package main

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"studio/internal/workspaceops"
)

func TestPreparationPlanningPortSharesPageReviewAndAuthorityBoundary(t *testing.T) {
	a := onComputer(t, t.TempDir())
	req := workspaceops.PlanRequest{Kind: "create", Target: filepath.Join(t.TempDir(), "new", "..", "chosen"), CreateFolder: true, Name: "Invented"}
	data := operationPackage(t, 1, "invented file")
	page, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: req, Package: data})
	if err != nil {
		t.Fatal(err)
	}
	binding := workspaceops.NewPlanningBinding(a.workspaceOperationContext(false), a.planWorkspaceOperation)
	t.Cleanup(func() { _ = binding.Shutdown(context.Background()) })
	goReview, err := binding.Port().PlanWorkspaceOperation(context.WithValue(context.Background(), workspaceOperationPersonKey{}, true), req, data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(page.Plan, goReview.Plan) {
		t.Fatal("page and Go planning differ")
	}
	if _, err = a.operationService().Begin(context.Background(), "invented-operation", goReview.Digest, goReview.Actions[0].Token); !errors.Is(err, workspaceops.ErrNotAuthorized) {
		t.Fatalf("port token supplied execution authority: %v", err)
	}
	for i := range data {
		data[i] = 0
	}
	// The returned token resolves in the same service, then remains subject to
	// the private page confirmation path.
	if _, err = a.BeginWorkspaceOperation("invented-operation", goReview.Digest, goReview.Actions[0].Token); err != nil {
		t.Fatalf("page could not resolve Go review: %v", err)
	}
}
