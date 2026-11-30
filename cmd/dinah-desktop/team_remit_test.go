package main

import (
	"context"
	"testing"

	"studio/internal/applet"
	"studio/internal/templateprep"
)

func TestSetRoleRemitActionUsesCallerAndDoesNotStartWork(t *testing.T) {
	a, c, lead, _ := duplicationApp(t)
	ctx := asChat(a, lead)
	before := len(c.calls.Snapshot())
	out, err := call(t, a.teamSetRemitHandler, ctx, map[string]any{"remit": "  Explicit root purpose\n"})
	if err != nil || out["sessionId"] != lead.ID() || out["remit"] != "  Explicit root purpose\n" {
		t.Fatalf("result %v: %v", out, err)
	}
	if len(c.calls.Snapshot()) != before {
		t.Fatal("editing started provider work")
	}
	tree, err := describeTeam(t, a, ctx, "")
	if err != nil || tree.Remit != "  Explicit root purpose\n" || tree.RemitSource != "kept" {
		t.Fatalf("root %+v: %v", tree, err)
	}
	if _, err = a.teamSetRemitHandler(context.Background(), `{"remit":"forged"}`); err == nil {
		t.Fatal("accepted untrusted caller")
	}
	if _, err = a.teamSetRemitHandler(ctx, `{"remit":"forged","caller":"other"}`); err == nil {
		t.Fatal("accepted caller field")
	}
	bundle, err := a.teamAppletBundle()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, action := range bundle.Manifest.Actions {
		if action.Ref != teamSetRemitAction {
			continue
		}
		found = true
		if action.Replay != "once" || len(action.Capabilities) != 1 || action.Capabilities[0] != "team.manage" {
			t.Fatalf("authority %+v", action)
		}
		if err := applet.Validate(action.InputSchema, `{"remit":"valid"}`); err != nil {
			t.Fatal(err)
		}
	}
	if !found || bundle.Handlers[teamSetRemitAction] == nil || len(bundle.Sources["team_remit.go"]) == 0 {
		t.Fatal("action or digest source missing")
	}
}

func TestSetRoleRemitRefreshesRealBusInventory(t *testing.T) {
	a, _, lead, _ := duplicationApp(t, "codex:remit-member")
	if _, err := a.RenameSession(lead.ID(), "Invented root"); err != nil {
		t.Fatal(err)
	}
	ctx := asChat(a, lead)
	if _, err := call(t, a.teamStart2Handler, ctx, map[string]any{"title": "Invented member", "brief": "Invented task", "remit": "Explicit member remit"}); err != nil {
		t.Fatal(err)
	}
	a.settings.WorkspaceRecords = []WorkspaceRecord{{ID: "w", ExecutionPath: lead.Cwd(), PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Path: lead.Cwd()}}}}
	view, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "w"})
	if err != nil || len(view.Teams) != 1 {
		t.Fatalf("initial inventory %+v: %v", view, err)
	}
	missing := false
	for _, f := range view.Findings {
		if f.Code == "missing_stored_remit" {
			missing = true
		}
	}
	if !missing {
		t.Fatal("missing root remit was hidden")
	}
	if _, err := call(t, a.teamSetRemitHandler, ctx, map[string]any{"remit": "Explicit root remit"}); err != nil {
		t.Fatal(err)
	}
	fresh, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "w", InventoryID: view.InventoryID, Freshness: view.Freshness})
	if err != nil || len(fresh.Teams) != 1 || fresh.Freshness == view.Freshness {
		t.Fatalf("refreshed inventory %+v: %v", fresh, err)
	}
	for _, f := range fresh.Findings {
		if f.Code == "missing_stored_remit" {
			t.Fatal("stored root remit did not reach inventory")
		}
	}
	if _, err = a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "w", InventoryID: fresh.InventoryID, Freshness: fresh.Freshness, LeadHandle: fresh.Teams[0].Handle}); err != nil {
		t.Fatalf("complete team refused: %v", err)
	}
}
