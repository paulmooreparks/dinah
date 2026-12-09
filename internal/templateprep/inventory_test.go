package templateprep

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/resource/localfs"
	"studio/internal/workspaces"
)

func inventoryFixture(t *testing.T) (*Service, *Observation) {
	t.Helper()
	root := t.TempDir()
	for n := range 5 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("file%d.bin", n)), []byte{byte(n)}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	observation := &Observation{Mapping: "mapping1", MetadataRevision: "metadata1", Folder: &localfs.Folder{Root: root}, Sources: []SourceCandidate{{Key: "private-source", Source: workspaces.TemplateSource{ID: "source1", Kind: "web", Name: "Invented", Locator: map[string]json.RawMessage{}}}}, Teams: []TeamCandidate{{Key: "private-team", Title: "Invented lead", Team: workspaces.TemplateTeam{Lead: workspaces.TemplateRole{ID: "lead", Title: "Invented lead", Remit: "Invented work", Provider: "invented"}}}}}
	s := NewService(context.Background(), func(_ context.Context, workspace string) (Observation, error) {
		if workspace != "workspace" {
			return Observation{}, fmt.Errorf("private missing workspace detail")
		}
		return *observation, nil
	})
	t.Cleanup(func() { _ = s.Shutdown(context.Background()) })
	return s, observation
}

func TestInventorySelectionPreservesListingCursorAndIdentities(t *testing.T) {
	s, _ := inventoryFixture(t)
	first, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", PageSize: 2})
	if err != nil || len(first.Files) != 2 || first.NextCursor == "" {
		t.Fatalf("first page: %+v %v", first, err)
	}
	changed, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, SourceHandles: []string{first.Sources[0].Handle}, LeadHandle: first.Teams[0].Handle, FolderCursor: first.NextCursor, PageSize: 2})
	if err != nil || changed.Freshness == first.Freshness || changed.FolderRevision != first.FolderRevision || changed.Team == nil || len(changed.Files) != 2 || changed.Files[0].ItemID == first.Files[0].ItemID {
		t.Fatalf("selection changed listing identity: %+v %v", changed, err)
	}
	preserved, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: changed.Freshness, FolderCursor: first.NextCursor, PageSize: 2})
	if err != nil || preserved.Freshness != changed.Freshness || preserved.Team == nil || preserved.Files[0].Handle != changed.Files[0].Handle {
		t.Fatal("paging changed selection or handles")
	}
	cleared, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: changed.Freshness, SourceHandles: []string{}, PageSize: 2})
	if err != nil || cleared.Team != nil || cleared.Sources[0].Selected || cleared.FolderRevision != first.FolderRevision || cleared.Files[0].Handle != first.Files[0].Handle {
		t.Fatal("atomic clearing lost stable listing")
	}
}

// A starter's file item IDs are kept across its revisions, so a later
// inventory, even in another run of the program, gives a file at the same
// path the same item ID.
func TestInventoryFileItemIDsAreStableAcrossInventories(t *testing.T) {
	ids := func(s *Service) map[string]string {
		view, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace"})
		if err != nil || len(view.Files) != 5 {
			t.Fatalf("inventory: %+v %v", view, err)
		}
		out := map[string]string{}
		for _, row := range view.Files {
			out[row.RelativePath] = row.ItemID
		}
		return out
	}
	s, observation := inventoryFixture(t)
	first := ids(s)
	again := NewService(context.Background(), func(context.Context, string) (Observation, error) { return *observation, nil })
	t.Cleanup(func() { _ = again.Shutdown(context.Background()) })
	second := ids(again)
	for path, id := range first {
		if second[path] != id {
			t.Errorf("%s: item ID %q became %q", path, id, second[path])
		}
	}
}

func TestInventoryForeignCursorRecoversOnlyExplicitWorkspace(t *testing.T) {
	s, _ := inventoryFixture(t)
	first, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, FolderCursor: "foreign", PageSize: 2})
	if err != nil || !got.ListingIncluded || len(got.Files) != 2 || len(got.Findings) != 1 || got.Findings[0].Code != "folder_cursor_invalid" || got.Files[0].Handle != first.Files[0].Handle {
		t.Fatalf("cursor recovery: %+v %v", got, err)
	}
}

func TestInventoryPreparationKeepsListingAndRefusesChangedRevision(t *testing.T) {
	s, observation := inventoryFixture(t)
	first, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	file := first.Files[0]
	prepared, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, PrepareFiles: []string{file.Handle}})
	if err != nil || prepared.ListingIncluded || len(prepared.Files) != 0 || len(prepared.PreparedFiles) != 1 || !prepared.PreparedFiles[0].Prepared || prepared.FolderRevision != first.FolderRevision || prepared.Freshness == first.Freshness {
		t.Fatalf("preparation replaced listing: %+v %v", prepared, err)
	}
	if err = os.WriteFile(filepath.Join(observation.Folder.Root, file.RelativePath), []byte{99}, 0600); err != nil {
		t.Fatal(err)
	}
	changed, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: prepared.Freshness, PrepareFiles: []string{file.Handle}})
	if err != nil || !changed.ListingIncluded || len(changed.PreparedFiles) != 0 || len(changed.Findings) != 1 || changed.Findings[0].Code != "file_changed" || changed.Files[0].Handle == file.Handle || changed.Files[0].ItemID != file.ItemID || changed.Files[0].Prepared {
		t.Fatalf("changed version refreshed silently: %+v %v", changed, err)
	}
}

func TestInventoryMetadataBudgetIsSharedAndRefusalKeepsExistingState(t *testing.T) {
	s, observation := inventoryFixture(t)
	value, _ := json.Marshal(strings.Repeat("x", 7<<20))
	observation.Sources[0].Source.Locator["large"] = value
	first, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace"}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace"})
	assertCode(t, err, "limit_exceeded")
	s.mu.Lock()
	count := len(s.inventories)
	retained := s.metadataBytes
	exists := s.inventories[first.InventoryID] != nil
	s.mu.Unlock()
	if count != 2 || !exists || retained > 16<<20 {
		t.Fatalf("refusal altered retained inventories: %d %d", count, retained)
	}
}

func TestUnselectableTeamHasVisibleFindingAndRefusesAtomically(t *testing.T) {
	s, observation := inventoryFixture(t)
	observation.Teams[0].Team.Lead.Remit = ""
	observation.Teams[0].Findings = []TemplateInventoryFinding{{ItemID: "lead", Code: "missing_stored_remit", Reason: "Invented lead has no stored lead remit and cannot be selected."}}
	first, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace"})
	if err != nil || len(first.Teams) != 1 || len(first.Findings) != 1 || first.Findings[0].Code != "missing_stored_remit" || first.Findings[0].ItemID != first.Teams[0].Handle {
		t.Fatalf("team disappeared without a finding: %+v %v", first, err)
	}
	_, err = s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, SourceHandles: []string{first.Sources[0].Handle}, LeadHandle: first.Teams[0].Handle})
	assertCode(t, err, "missing_stored_remit")
	again, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness})
	if err != nil || again.Team != nil || again.Sources[0].Selected || again.Freshness != first.Freshness {
		t.Fatal("invalid team changed the selection")
	}
}

func TestSameTitleInvalidTeamsFindingsBindToOpaqueRows(t *testing.T) {
	s, observation := inventoryFixture(t)
	observation.Teams = []TeamCandidate{
		{Key: "private-first", Title: "Same title", Findings: []TemplateInventoryFinding{{Code: "missing_stored_remit", Reason: "First invented role needs a remit."}}},
		{Key: "private-second", Title: "Same title", Findings: []TemplateInventoryFinding{{Code: "missing_stored_remit", Reason: "Second invented role needs a remit."}}},
	}
	first, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace"})
	if err != nil || len(first.Teams) != 2 || len(first.Findings) != 2 {
		t.Fatalf("inventory: %+v %v", first, err)
	}
	if first.Teams[0].Handle == first.Teams[1].Handle {
		t.Fatal("same title collapsed identities")
	}
	for i, team := range first.Teams {
		if first.Findings[i].ItemID != team.Handle || strings.Contains(team.Handle, "private-") {
			t.Fatal("finding attached to wrong row or exposed a registry identity")
		}
		_, err = s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness, LeadHandle: team.Handle})
		assertCode(t, err, "missing_stored_remit")
		if !strings.Contains(err.Error(), []string{"First invented", "Second invented"}[i]) {
			t.Fatal("selection returned another team's finding")
		}
	}
	observation.MetadataRevision = "replacement"
	refreshed, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: first.Freshness})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: first.InventoryID, Freshness: refreshed.Freshness, LeadHandle: first.Teams[0].Handle})
	if err == nil {
		t.Fatal("old candidate revision handle remained selectable")
	}
}
