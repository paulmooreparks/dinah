package main

import (
	"context"
	"errors"
	"testing"

	"studio/internal/workspaceops"
)

func TestValidateWorkspaceTemplateDoesNotInitializeHostState(t *testing.T) {
	a := &App{}
	result, err := a.ValidateWorkspaceTemplate([]byte(`{"format":"dinah-workspace-template","version":1,"id":"invented","revision":1,"title":"Invented template"}`))
	if err != nil || result.Digest == "" || result.ItemIDs == nil || result.Findings == nil {
		t.Fatalf("pure page validation: %+v, %v", result, err)
	}
	if a.workspaceOperations.service != nil {
		t.Fatal("validation initialized an operation service")
	}
}

func TestValidateWorkspaceTemplateClassifiesPackageFailure(t *testing.T) {
	a := &App{}
	_, err := a.ValidateWorkspaceTemplate([]byte("invalid"))
	var problem *workspaceops.Problem
	if !errors.As(err, &problem) || problem.Code != "invalid_package" {
		t.Fatalf("package failure: %v", err)
	}
}

func TestValidateWorkspaceTemplatePreservesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := &App{ctx: ctx}
	_, err := a.ValidateWorkspaceTemplate([]byte("invalid"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("validation cancellation: %v", err)
	}
}
