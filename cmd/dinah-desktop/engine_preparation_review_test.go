package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/bus"
	"studio/internal/templateprep"
)

func TestEngineReviewPreparationObservationPreservesCancellationAuthority(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sample.txt"), []byte("invented"), 0600); err != nil {
		t.Fatal(err)
	}
	a := onComputer(t, root)
	a.settings.WorkspaceRecords = []WorkspaceRecord{{ID: "explicit", PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Path: root}}}}
	_, owner, err := a.bindTemplatePreparation("review-fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Shutdown(context.Background())
	cancelMetadata := false
	a.templatePreparation.metadata = func(context.Context) (bus.TemplatePreparationView, bool, error) {
		if cancelMetadata {
			return bus.TemplatePreparationView{}, true, fmt.Errorf("invented wrapped cancellation: %w", context.Canceled)
		}
		return bus.TemplatePreparationView{}, true, nil
	}
	view, err := a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit"})
	if err != nil {
		t.Fatal(err)
	}
	view, err = a.InventoryWorkspaceTemplate(templateprep.TemplateInventoryRequest{WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness, PrepareFiles: []string{view.Files[0].Handle}})
	if err != nil {
		t.Fatal(err)
	}
	confirm := templateprep.ConfirmWorkspaceTemplateFileReadRequest{Consumer: "review-fixture", WorkspaceID: "explicit", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{view.PreparedFiles[0].Handle}}
	cancelMetadata = true
	if _, err = a.ConfirmWorkspaceTemplateFileRead(confirm); !errors.Is(err, context.Canceled) {
		t.Errorf("observation cancellation identity lost: %v", err)
	}
	cancelMetadata = false
	if _, err = a.ConfirmWorkspaceTemplateFileRead(confirm); err != nil {
		t.Errorf("cancellation retired unchanged authority: %v", err)
	}
}

func TestEngineReviewPreparationBindingHonorsClosedAppAdmission(t *testing.T) {
	a := onComputer(t, t.TempDir())
	a.preparationService()
	defer a.preparationService().Shutdown(context.Background())
	// This is the interval after shutdown publishes its flag and snapshots
	// owners, before it closes the shared service outside the App mutex.
	a.templatePreparation.mu.Lock()
	a.templatePreparation.closed = true
	a.templatePreparation.mu.Unlock()
	ports, owner, err := a.bindTemplatePreparation("too-late")
	if owner != nil {
		defer owner.Shutdown(context.Background())
	}
	if err == nil || ports.Planning != nil || ports.Files != nil {
		t.Fatalf("closed App admitted a new owner: ports=%+v err=%v", ports, err)
	}
}
