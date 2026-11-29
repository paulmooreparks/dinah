package templateprep

import (
	"context"
	"os"
	"path/filepath"
	"studio/internal/resource/localfs"
	"testing"
)

func staleFirstFolder(t *testing.T, s *Service, path string) {
	t.Helper()
	observe := s.observe
	valid, err := observe(context.Background(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(valid.Folder.Root, path))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err = os.WriteFile(filepath.Join(root, path), body, 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.observe = func(ctx context.Context, id string) (Observation, error) {
		calls++
		if calls == 1 {
			stale := valid
			stale.Mapping = "not-the-confirmed-mapping"
			stale.Folder = &localfs.Folder{Root: root}
			return stale, nil
		}
		return observe(ctx, id)
	}
}

func TestReviewReadRejectsMismatchedFolderObservation(t *testing.T) {
	s, view := preparedFixture(t)
	port, session, request := openReadSession(t, s, view)
	staleFirstFolder(t, s, view.PreparedFiles[0].RelativePath)
	got, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if len(got.Files) != 0 {
		t.Fatalf("read returned %d file(s) from a mismatched folder observation", len(got.Files))
	}
	if err == nil && (len(got.Findings) == 0 || got.Findings[0].Code != "stale_inventory") {
		t.Fatalf("mismatch not classified as stale: %+v", got.Findings)
	}
}

func TestReviewConfirmationRejectsMismatchedFolderObservation(t *testing.T) {
	s, view := preparedFixture(t)
	if _, err := s.RegisterConsumer("reader"); err != nil {
		t.Fatal(err)
	}
	staleFirstFolder(t, s, view.PreparedFiles[0].RelativePath)
	got, err := s.ConfirmForRegistration(context.Background(), "reader", ConfirmWorkspaceTemplateFileReadRequest{Consumer: "reader", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{view.PreparedFiles[0].Handle}})
	if err == nil || got.Grant != "" {
		t.Fatal("confirmation issued a grant after reading a mismatched folder observation")
	}
}

func TestReviewSelectionRevocationReleasesGrantCapacity(t *testing.T) {
	s, view := preparedFixture(t)
	if _, err := s.RegisterConsumer("reader"); err != nil {
		t.Fatal(err)
	}
	handle := view.PreparedFiles[0].Handle
	for n := 0; n < 33; n++ {
		sources := []string{}
		if n%2 == 0 {
			sources = []string{view.Sources[0].Handle}
		}
		next, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, SourceHandles: sources})
		if err != nil {
			t.Fatal(err)
		}
		view = next
		_, err = s.ConfirmForRegistration(context.Background(), "reader", ConfirmWorkspaceTemplateFileReadRequest{Consumer: "reader", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{handle}})
		if err != nil {
			t.Fatalf("confirmation %d refused although earlier selections are revoked: %v", n+1, err)
		}
	}
}

func TestSelectionRevocationReleasesSessionCapacity(t *testing.T) {
	s, view := preparedFixture(t)
	port, err := s.RegisterConsumer("reader")
	if err != nil {
		t.Fatal(err)
	}
	handle := view.PreparedFiles[0].Handle
	for n := 0; n < 20; n++ {
		sources := []string{}
		if n%2 == 0 {
			sources = []string{view.Sources[0].Handle}
		}
		view, err = s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, SourceHandles: sources})
		if err != nil {
			t.Fatal(err)
		}
		grant, err := s.ConfirmForRegistration(context.Background(), "reader", ConfirmWorkspaceTemplateFileReadRequest{Consumer: "reader", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{handle}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = port.BeginWorkspaceTemplateFileRead(context.Background(), BeginWorkspaceTemplateFileReadRequest{Grant: grant.Grant, WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness})
		if err != nil {
			t.Fatalf("session %d: %v", n+1, err)
		}
		s.mu.Lock()
		retained := len(s.sessions)
		s.mu.Unlock()
		if retained != 1 {
			t.Fatalf("retained %d sessions after selection replacement", retained)
		}
	}
}

func TestFolderObservationMetadataMustMatch(t *testing.T) {
	for _, confirm := range []bool{false, true} {
		t.Run(map[bool]string{false: "read", true: "confirm"}[confirm], func(t *testing.T) {
			s, view := preparedFixture(t)
			port, session, request := openReadSession(t, s, view)
			observe := s.observe
			calls := 0
			s.observe = func(ctx context.Context, id string) (Observation, error) {
				got, err := observe(ctx, id)
				calls++
				if calls == 1 {
					got.MetadataRevision = "different-metadata"
				}
				return got, err
			}
			if confirm {
				got, err := s.ConfirmForRegistration(context.Background(), "reader", ConfirmWorkspaceTemplateFileReadRequest{Consumer: "reader", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: request.FileHandles})
				if err == nil || got.Grant != "" {
					t.Fatal("metadata mismatch issued a grant")
				}
			} else {
				got, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
				if err == nil || len(got.Files) != 0 {
					t.Fatal("metadata mismatch returned bytes")
				}
			}
		})
	}
}
