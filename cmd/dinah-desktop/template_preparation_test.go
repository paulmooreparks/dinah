package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"encoding/json"
	"studio/internal/acp"
	"studio/internal/bus"
	"studio/internal/sessionhost"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

func TestPreparationExplicitWorkspaceAndNoBusInitialization(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sample.txt"), []byte("invented"), 0600); err != nil {
		t.Fatal(err)
	}
	a := onComputer(t, root)
	a.settings.WorkspaceRecords = []WorkspaceRecord{{ID: "explicit", PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Name: "Files", Path: root}}}}
	view, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit"})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Files) != 1 || view.Files[0].RelativePath != "sample.txt" {
		t.Fatalf("listing: %+v", view.Files)
	}
	if a.busService != nil || a.workspaceOperations.service != nil {
		t.Fatal("inventory initialized a writable service")
	}
	if _, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "unknown"}); err == nil {
		t.Fatal("unknown workspace fell back to current directory")
	}
	if err := a.preparationService().Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestPreparationLiveOptionsUseLocalRuntimeWithoutOpeningHistory(t *testing.T) {
	a := onComputer(t, t.TempDir())
	a.settings.BusSessions = map[string]string{"chat": "bus"}
	a.settings.SessionProviders = map[string]string{"chat": "old-provider"}
	live := sessionhost.NewConversation(sessionhost.Identity{ID: "chat", Provider: "codex"}, sessionhost.InitialActivity{}, false, false)
	live.UpdateOptions([]acp.ConfigOption{{ID: "model", Category: "model", Type: "select", CurrentValue: json.RawMessage(`"invented-model"`)}, {ID: "effort", Category: "thought_level", CurrentValue: json.RawMessage(`"high"`)}, {ID: "mode", Category: "mode", CurrentValue: json.RawMessage(`"all"`)}, {ID: "apiToken", CurrentValue: json.RawMessage(`"private-value"`)}})
	a.mu.Lock()
	a.runtime.PutConversationLocked("chat", live)
	provider, model, options, ok := a.preparationRoleSettings("bus")
	a.mu.Unlock()
	if !ok || provider != "codex" || model != "invented-model" || options["effort"] != "high" || len(options) != 1 {
		t.Fatalf("projection: %s %s %+v %v", provider, model, options, ok)
	}
}

func TestPreparationPageConfirmationRequiresExistingCapturedConsumer(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sample.txt"), []byte("invented"), 0600); err != nil {
		t.Fatal(err)
	}
	a := onComputer(t, root)
	a.settings.WorkspaceRecords = []WorkspaceRecord{{ID: "explicit", PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Path: root}}}}
	ports, owner, err := a.bindTemplatePreparation("invented-service")
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Shutdown(context.Background())
	other, otherOwner, err := a.bindTemplatePreparation("other-service")
	if err != nil {
		t.Fatal(err)
	}
	defer otherOwner.Shutdown(context.Background())
	view, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit"})
	if err != nil {
		t.Fatal(err)
	}
	view, err = a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness, PrepareFiles: []string{view.Files[0].Handle}})
	if err != nil {
		t.Fatal(err)
	}
	req := templateprep.ConfirmWorkspaceTemplateFileReadRequest{Consumer: "unknown", WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{view.PreparedFiles[0].Handle}}
	if _, err := a.ConfirmWorkspaceTemplateFileRead(req); !errors.Is(err, workspaceops.ErrNotAuthorized) {
		t.Fatalf("unknown: %v", err)
	}
	req.Consumer = "invented-service"
	grant, err := a.ConfirmWorkspaceTemplateFileRead(req)
	if err != nil {
		t.Fatal(err)
	}
	begin := templateprep.BeginWorkspaceTemplateFileReadRequest{Grant: grant.Grant, WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness}
	if _, err := other.Files.BeginWorkspaceTemplateFileRead(context.Background(), begin); !errors.Is(err, workspaceops.ErrNotAuthorized) {
		t.Fatalf("cross-consumer: %v", err)
	}
	session, err := ports.Files.BeginWorkspaceTemplateFileRead(context.Background(), begin)
	if err != nil {
		t.Fatal(err)
	}
	read, err := a.ReadWorkspaceTemplateFiles(session.Session, templateprep.ReadWorkspaceTemplateFilesRequest{WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: req.FileHandles})
	if err != nil || len(read.Files) != 1 || string(read.Files[0].Data) != "invented" {
		t.Fatalf("page parity: %+v %v", read, err)
	}
	owner.CloseAdmission()
	if _, err := a.ConfirmWorkspaceTemplateFileRead(req); !errors.Is(err, workspaceops.ErrNotAuthorized) {
		t.Fatalf("closed: %v", err)
	}
}

func TestPreparationTeamUsesStoredRemitsAndIgnoresHeartbeat(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sample.txt"), []byte("invented"), 0600); err != nil {
		t.Fatal(err)
	}
	a := onComputer(t, root)
	a.settings.WorkspaceRecords = []WorkspaceRecord{{ID: "explicit", ExecutionPath: root, PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Path: root}}}}
	a.settings.BusSessions = map[string]string{"lead-chat": "private-lead", "member-chat": "private-member"}
	a.settings.SessionProviders = map[string]string{"lead-chat": "codex", "member-chat": "codex"}
	svc := a.preparationService()
	defer svc.Shutdown(context.Background())
	metadata := bus.TemplatePreparationView{Sessions: []bus.Session{{ID: "private-lead", WorkspacePath: root, Title: "Invented lead"}, {ID: "private-member", WorkspacePath: root, Title: "Invented member"}}, Members: []bus.TeamMember{{Session: "private-member", Lead: "private-lead", Remit: "Stored member remit"}}}
	a.templatePreparation.metadata = func(context.Context) (bus.TemplatePreparationView, bool, error) { return metadata, true, nil }
	view, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit"})
	if err != nil || len(view.Teams) != 1 {
		t.Fatalf("team: %+v %v", view, err)
	}
	found := false
	for _, f := range view.Findings {
		if f.Code == "missing_stored_remit" {
			found = true
		}
		if strings.Contains(f.ItemID, "private-") {
			t.Fatal("private identity leaked")
		}
	}
	if !found {
		t.Fatal("root remit omission was silent")
	}
	metadata.Sessions[0].LastSeen = "heartbeat changed"
	next, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness})
	if err != nil || next.Freshness != view.Freshness {
		t.Fatalf("heartbeat invalidated authority: %v", err)
	}
	_, err = a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness, LeadHandle: view.Teams[0].Handle})
	var problem *workspaceops.Problem
	if !errors.As(err, &problem) || problem.Code != "missing_stored_remit" {
		t.Fatalf("selection: %v", err)
	}
	metadata.RoleRemits = []bus.TemplatePreparationRoleRemit{{Session: "private-lead", Remit: "Explicit root remit"}}
	refreshed, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit"})
	if err != nil || len(refreshed.Teams) != 1 {
		t.Fatalf("refreshed: %+v %v", refreshed, err)
	}
	for _, finding := range refreshed.Findings {
		if finding.Code == "missing_stored_remit" {
			t.Fatal("explicit root remit remained missing")
		}
	}
	selected, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit", InventoryID: refreshed.InventoryID, Freshness: refreshed.Freshness, LeadHandle: refreshed.Teams[0].Handle})
	if err != nil {
		t.Fatalf("complete team refused: %v", err)
	}
	if len(refreshed.Files) == 0 {
		t.Fatal("initial refreshed listing omitted the invented file")
	}
	selected, err = a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit", InventoryID: selected.InventoryID, Freshness: selected.Freshness, PrepareFiles: []string{refreshed.Files[0].Handle}})
	if err != nil {
		t.Fatal(err)
	}
	ports, owner, err := a.bindTemplatePreparation("remit-revalidation")
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Shutdown(context.Background())
	grant, err := a.ConfirmWorkspaceTemplateFileRead(templateprep.ConfirmWorkspaceTemplateFileReadRequest{Consumer: "remit-revalidation", WorkspaceID: "explicit", InventoryID: selected.InventoryID, Freshness: selected.Freshness, FileHandles: []string{selected.PreparedFiles[0].Handle}})
	if err != nil {
		t.Fatal(err)
	}
	metadata.RoleRemits[0].Remit = "Revised root remit"
	session, err := ports.Files.BeginWorkspaceTemplateFileRead(context.Background(), templateprep.BeginWorkspaceTemplateFileReadRequest{Grant: grant.Grant, WorkspaceID: "explicit", InventoryID: selected.InventoryID, Freshness: selected.Freshness})
	if err != nil {
		t.Fatal(err)
	}
	read, err := ports.Files.ReadWorkspaceTemplateFiles(context.Background(), session.Session, templateprep.ReadWorkspaceTemplateFilesRequest{WorkspaceID: "explicit", InventoryID: selected.InventoryID, Freshness: selected.Freshness, FileHandles: []string{selected.PreparedFiles[0].Handle}})
	if err == nil && len(read.Findings) == 0 || len(read.Files) != 0 {
		t.Fatal("remit edit retained old confirmed read authority")
	}
	changed, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit", InventoryID: selected.InventoryID, Freshness: selected.Freshness})
	if err != nil || changed.Freshness == selected.Freshness {
		t.Fatalf("remit edit did not refresh inventory: %v", err)
	}
}

func TestPreparationNestedTeamAndAllowanceProjectionIsPortable(t *testing.T) {
	root := t.TempDir()
	a := onComputer(t, root)
	a.preparationService()
	defer a.preparationService().Shutdown(context.Background())
	a.settings.BusSessions = map[string]string{"lead-chat": "private-lead", "member-chat": "private-member"}
	a.settings.SessionProviders = map[string]string{"lead-chat": "codex", "member-chat": "codex"}
	metadata := bus.TemplatePreparationView{Sessions: []bus.Session{{ID: "private-lead", WorkspacePath: root, Title: "Invented lead"}, {ID: "private-member", WorkspacePath: root, Title: "Invented member"}}, Members: []bus.TeamMember{{Session: "private-lead", Lead: "outside", Remit: "Stored lead remit"}, {Session: "private-member", Lead: "private-lead", Remit: "Stored member remit"}}, Allowances: []bus.TemplatePreparationAllowance{{Lead: "private-lead", Provider: "invented", Allowance: 23}}, Rooms: []bus.Room{{Name: "private-group", Title: "Invented group", Lead: "private-lead", Budget: bus.NoTurnBudget, Members: []bus.RoomMember{{Kind: "session", Key: "private-lead"}, {Kind: "session", Key: "private-member"}}}}}
	projected, err := a.projectPreparationTeams(WorkspaceRecord{ID: "explicit", ExecutionPath: root}, metadata)
	if err != nil || len(projected) != 1 || len(projected[0].Findings) != 0 {
		t.Fatalf("projection: %+v %v", projected, err)
	}
	team := projected[0].Team
	if len(team.Members) != 1 || team.Members[0].Lead != team.Lead.ID || len(team.Budgets) != 1 || len(team.Groups) != 1 || team.Groups[0].TurnBudget != nil {
		t.Fatalf("team: %+v", team)
	}
	set, err := workspaces.ReadTemplateAllowanceSet(team.Budgets[0])
	if err != nil || set.Lead != team.Lead.ID || set.Allowances[0].Allowance != 23 {
		t.Fatalf("allowances: %+v %v", set, err)
	}
	raw, err := json.Marshal(team)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "outside") || strings.Contains(string(raw), "unit") {
		t.Fatalf("runtime identity leaked: %s", raw)
	}
	again, err := a.projectPreparationTeams(WorkspaceRecord{ID: "explicit", ExecutionPath: root}, metadata)
	if err != nil || again[0].Team.Lead.ID != team.Lead.ID {
		t.Fatal("portable identity changed without metadata change")
	}
}
