package templateprep

import (
	"context"
	"errors"
	"testing"
)

func TestReviewObservedMappingMismatchPermanentlyRevokesSession(t *testing.T) {
	s, view := preparedFixture(t)
	port, session, request := openReadSession(t, s, view)
	staleFirstFolder(t, s, view.PreparedFiles[0].RelativePath)
	got, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if err == nil || len(got.Files) != 0 {
		t.Fatal("first mismatched observation was not refused")
	}
	// Later observations match again. The detected mapping change must still
	// require renewed inventory and confirmation, rather than revive this token.
	got, err = port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if len(got.Files) != 0 || err == nil {
		t.Fatal("session revived after an observed mapping mismatch without renewed confirmation")
	}
}

func TestObservedSourceFailureRevokesAuthority(t *testing.T) {
	for _, mode := range []string{"metadata", "missing-root", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			s, view := preparedFixture(t)
			port, session, request := openReadSession(t, s, view)
			observe := s.observe
			s.observe = func(ctx context.Context, id string) (Observation, error) {
				got, err := observe(ctx, id)
				switch mode {
				case "metadata":
					got.MetadataRevision = "changed"
				case "missing-root":
					got.Folder = nil
				case "unavailable":
					return Observation{}, errors.New("source unavailable")
				}
				return got, err
			}
			got, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
			if err == nil || len(got.Files) != 0 {
				t.Fatal("changed source was accepted")
			}
			s.observe = observe
			got, err = port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
			if err == nil || len(got.Files) != 0 {
				t.Fatal("revoked session revived")
			}
			s.mu.Lock()
			retained := len(s.sessions) + len(s.grants)
			fresh := s.inventories[view.InventoryID].View.Freshness
			s.mu.Unlock()
			if retained != 0 || fresh == view.Freshness {
				t.Fatal("stale authority retained")
			}
		})
	}
}

func TestObservationCancellationPreservesSessionForRetry(t *testing.T) {
	s, view := preparedFixture(t)
	port, session, request := openReadSession(t, s, view)
	observe := s.observe
	s.observe = func(context.Context, string) (Observation, error) { return Observation{}, context.Canceled }
	_, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	s.observe = observe
	got, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if err != nil || len(got.Files) != 1 {
		t.Fatalf("retry failed: %v", err)
	}
}
