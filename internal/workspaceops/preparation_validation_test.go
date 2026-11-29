package workspaceops

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"studio/internal/workspaces"
)

func TestPreparationValidationMatchesPlanningIdentity(t *testing.T) {
	pkg := stockPackage(t, "Invented stock file")
	validation, err := workspaces.ValidateTemplate(context.Background(), pkg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := BuildPlan(context.Background(), PlanRequest{Kind: "create", Target: "target"}, pkg,
		Environment{Target: "target", Root: "root", RootExists: true, Files: map[string]FileObservation{"notes.txt": {}}})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range plan.Items {
		if item.ID != "@workspace" && item.ID != "@template" {
			ids = append(ids, item.ID)
		}
	}
	if validation.Digest != plan.TemplateDigest || !reflect.DeepEqual(validation.ItemIDs, ids) {
		t.Fatalf("validation identity differs from plan: %+v, %v", validation, ids)
	}
	if validation.Findings == nil || len(validation.Findings) != 0 {
		t.Fatal("valid package must return an empty findings array")
	}
}

func TestPreparationValidationRefusesInvalidPackageWithoutTarget(t *testing.T) {
	for _, data := range [][]byte{nil, []byte(`{"format":"unexpected"}`), []byte(`{"token":"invented"}`)} {
		result, err := workspaces.ValidateTemplate(context.Background(), data)
		if err == nil || result.Digest != "" || len(result.ItemIDs) != 0 {
			t.Fatal("invalid package acquired a validation identity")
		}
	}
}

func TestPreparationValidationHonorsCancellationBeforeDecoding(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := workspaces.ValidateTemplate(ctx, []byte("invalid"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled validation decoded the package: %v", err)
	}
}
