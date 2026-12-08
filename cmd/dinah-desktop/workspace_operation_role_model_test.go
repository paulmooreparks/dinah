package main

import (
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/acp"
)

// A role's model is applied when its program offers it, and only a model the
// program does not offer is reported as not applied, by name. The plan once
// said "Per-role models are not applied in this build" for every role that
// asked for a model, and every chat kept its program's default.
func TestWorkspaceOperationAppliesEachRolesOfferedModel(t *testing.T) {
	a, conn := teamTestApp(t)
	conn.newIDs = []string{"codex:lead", "codex:member", "codex:nested"}
	root := filepath.Join(t.TempDir(), "team-workspace")
	req := teamOperationRequest(root, "")
	req.Package = teamOperationPackage(t)
	// The package asks every role for invented-model, which the program does
	// not offer; the person chooses one it does offer for the lead.
	lead := req.Choices["lead"]
	lead.Model = "changed"
	req.Choices["lead"] = lead
	// The program's saved list of models is the one the chats will report.
	a.mu.Lock()
	a.settings.Catalog = conn.options
	a.settings.ProviderCatalogs = map[string][]acp.ConfigOption{"codex": conn.options}
	a.mu.Unlock()
	review, err := a.PlanWorkspaceOperation(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range review.Plan.Items {
		if item.Kind != "role" {
			continue
		}
		offered := item.ID == "lead"
		named := len(item.NotApplied) == 1 && item.NotApplied[0].ID == "model" && strings.Contains(item.NotApplied[0].Reason, `"invented-model"`)
		if offered && len(item.NotApplied) != 0 || !offered && !named {
			t.Fatalf("before the person confirms, role %s's model notice is %+v", item.ID, item.NotApplied)
		}
	}
	view, err := a.BeginWorkspaceOperation("team-create", review.Plan.Digest, review.Actions[0].Token)
	if err != nil {
		t.Fatal(err)
	}
	if view.Record.State != "finished" {
		t.Fatalf("operation = %s: %+v", view.Record.State, view.Record.Items)
	}
	got := view.Roles["lead"]
	if got.Model != "changed" || len(got.NotApplied) != 0 {
		t.Fatalf("the lead's offered model was not applied: model %q, not applied %+v", got.Model, got.NotApplied)
	}
	for _, id := range []string{"member", "nested"} {
		r := view.Roles[id]
		if len(r.NotApplied) != 1 || r.NotApplied[0].ID != "model" || !strings.Contains(r.NotApplied[0].Reason, `"invented-model"`) {
			t.Fatalf("role %s's model the program does not offer is not reported by name: %+v", id, r.NotApplied)
		}
	}
}
