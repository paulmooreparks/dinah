package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/bus"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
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
}
