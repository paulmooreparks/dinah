package templateprep

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"studio/internal/workspaceops"
)

func preparedFixture(t *testing.T) (*Service, TemplateInventory) {
	t.Helper()
	s, _ := inventoryFixture(t)
	view, err := s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace"})
	if err != nil {
		t.Fatal(err)
	}
	handles := []string{view.Files[0].Handle, view.Files[1].Handle}
	view, err = s.Inventory(context.Background(), TemplateInventoryRequest{WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, PrepareFiles: handles})
	if err != nil {
		t.Fatal(err)
	}
	return s, view
}

func openReadSession(t *testing.T, s *Service, view TemplateInventory) (TemplatePreparationFiles, WorkspaceTemplateFileReadSession, ReadWorkspaceTemplateFilesRequest) {
	t.Helper()
	port, err := s.RegisterConsumer("reader")
	if err != nil {
		t.Fatal(err)
	}
	handles := []string{view.PreparedFiles[0].Handle}
	grant, err := s.ConfirmForRegistration(context.Background(), "reader", ConfirmWorkspaceTemplateFileReadRequest{Consumer: "reader", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: handles})
	if err != nil {
		t.Fatal(err)
	}
	session, err := port.BeginWorkspaceTemplateFileRead(context.Background(), BeginWorkspaceTemplateFileReadRequest{Grant: grant.Grant, WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness})
	if err != nil {
		t.Fatal(err)
	}
	return port, session, ReadWorkspaceTemplateFilesRequest{WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: handles}
}

func TestConcurrentReadReservationCancellationAndRetry(t *testing.T) {
	s, view := preparedFixture(t)
	port, session, request := openReadSession(t, s, view)
	observe := s.observe
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	s.observe = func(ctx context.Context, id string) (Observation, error) {
		once.Do(func() { close(entered) })
		select {
		case <-release:
			return observe(ctx, id)
		case <-ctx.Done():
			return Observation{}, ctx.Err()
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := port.ReadWorkspaceTemplateFiles(ctx, session.Session, request); done <- err }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("read did not enter")
	}
	_, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	assertCode(t, err, "busy")
	cancel()
	select {
	case err = <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled read did not finish")
	}
	close(release)
	files, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if err != nil || len(files.Files) != 1 {
		t.Fatalf("cancelled reservation consumed handle: %+v %v", files, err)
	}
}

func TestConsumerCloseCancelsAndJoinsRead(t *testing.T) {
	s, view := preparedFixture(t)
	port, session, request := openReadSession(t, s, view)
	entered := make(chan struct{})
	s.observe = func(ctx context.Context, _ string) (Observation, error) {
		close(entered)
		<-ctx.Done()
		return Observation{}, ctx.Err()
	}
	done := make(chan error, 1)
	go func() {
		_, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("read did not enter")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.CloseConsumer(ctx, "reader"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("close did not join read")
	}
	s.mu.Lock()
	active := s.active
	reads := s.inventories[view.InventoryID].Reads
	s.mu.Unlock()
	if active != 0 || reads != 0 {
		t.Fatal("close retained admitted work")
	}
	_, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	assertCode(t, err, "not_authorized")
}

func TestChangedFileRevokesReadSessionWithoutReturningBytes(t *testing.T) {
	s, view := preparedFixture(t)
	port, session, request := openReadSession(t, s, view)
	observation, err := s.observe(context.Background(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(observation.Folder.Root, view.PreparedFiles[0].RelativePath), []byte{99}, 0600); err != nil {
		t.Fatal(err)
	}
	result, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if err != nil || len(result.Files) != 0 || len(result.Findings) != 1 || result.Findings[0].Code != "file_changed" {
		t.Fatalf("changed file returned bytes: %+v %v", result, err)
	}
	_, err = port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	assertCode(t, err, "not_authorized")
}

func TestReadSessionDeadlineDoesNotFollowGrantDeadline(t *testing.T) {
	s, view := preparedFixture(t)
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	port, err := s.RegisterConsumer("clock")
	if err != nil {
		t.Fatal(err)
	}
	handles := []string{view.PreparedFiles[0].Handle, view.PreparedFiles[1].Handle}
	grant, err := s.ConfirmForRegistration(context.Background(), "clock", ConfirmWorkspaceTemplateFileReadRequest{Consumer: "clock", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: handles})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(4 * time.Minute)
	session, err := port.BeginWorkspaceTemplateFileRead(context.Background(), BeginWorkspaceTemplateFileReadRequest{Grant: grant.Grant, WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	request := ReadWorkspaceTemplateFilesRequest{WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: handles[:1]}
	result, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	if err != nil || len(result.Files) != 1 {
		t.Fatal("grant expiry shortened the session")
	}
	now = now.Add(28 * time.Minute)
	request.FileHandles = handles[1:]
	_, err = port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request)
	assertCode(t, err, "not_authorized")
}

func TestConsumersShareGrantAndSessionAdmission(t *testing.T) {
	s, view := preparedFixture(t)
	ports := map[string]TemplatePreparationFiles{}
	for _, name := range []string{"a", "b"} {
		p, err := s.RegisterConsumer(name)
		if err != nil {
			t.Fatal(err)
		}
		ports[name] = p
	}
	handle := view.PreparedFiles[0].Handle
	confirm := func(name string) (WorkspaceTemplateFileReadGrant, error) {
		return s.ConfirmForRegistration(context.Background(), name, ConfirmWorkspaceTemplateFileReadRequest{Consumer: name, WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{handle}})
	}
	begin := func(name string, g WorkspaceTemplateFileReadGrant) (WorkspaceTemplateFileReadSession, error) {
		return ports[name].BeginWorkspaceTemplateFileRead(context.Background(), BeginWorkspaceTemplateFileReadRequest{Grant: g.Grant, WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness})
	}
	var first WorkspaceTemplateFileReadSession
	for n := range 16 {
		name := "a"
		if n%2 == 1 {
			name = "b"
		}
		grant, err := confirm(name)
		if err != nil {
			t.Fatal(err)
		}
		session, err := begin(name, grant)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			first = session
		}
	}
	grant, err := confirm("b")
	if err != nil {
		t.Fatal(err)
	}
	_, err = begin("b", grant)
	assertCode(t, err, "busy")
	result, err := ports["a"].ReadWorkspaceTemplateFiles(context.Background(), first.Session, ReadWorkspaceTemplateFilesRequest{WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{handle}})
	if err != nil || len(result.Files) != 1 {
		t.Fatal(err)
	}
	if _, err = begin("b", grant); err != nil {
		t.Fatal("completion did not release active session capacity")
	}
	for n := range 32 {
		name := "a"
		if n%2 == 1 {
			name = "b"
		}
		if _, err = confirm(name); err != nil {
			t.Fatalf("grant %d: %v", n, err)
		}
	}
	_, err = confirm("a")
	assertCode(t, err, "busy")
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var p *workspaceops.Problem
	if !errors.As(err, &p) || p.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestReadGrantSingleRedemptionAndConfirmedHandleConsumption(t *testing.T) {
	s, view := preparedFixture(t)
	a, err := s.RegisterConsumer("consumer-a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.RegisterConsumer("consumer-b")
	if err != nil {
		t.Fatal(err)
	}
	handles := []string{view.PreparedFiles[0].Handle, view.PreparedFiles[1].Handle}
	grant, err := s.ConfirmForRegistration(context.Background(), "consumer-a", ConfirmWorkspaceTemplateFileReadRequest{Consumer: "consumer-a", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: handles})
	if err != nil {
		t.Fatal(err)
	}
	req := BeginWorkspaceTemplateFileReadRequest{Grant: grant.Grant, WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness}
	_, err = b.BeginWorkspaceTemplateFileRead(context.Background(), req)
	assertCode(t, err, "not_authorized")
	session, err := a.BeginWorkspaceTemplateFileRead(context.Background(), req)
	if err != nil || session.Remaining != 2 {
		t.Fatalf("redemption: %+v %v", session, err)
	}
	_, err = a.BeginWorkspaceTemplateFileRead(context.Background(), req)
	assertCode(t, err, "grant_used")
	read := ReadWorkspaceTemplateFilesRequest{WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: handles[:1]}
	files, err := a.ReadWorkspaceTemplateFiles(context.Background(), session.Session, read)
	if err != nil || len(files.Files) != 1 {
		t.Fatalf("read: %+v %v", files, err)
	}
	_, err = a.ReadWorkspaceTemplateFiles(context.Background(), session.Session, read)
	assertCode(t, err, "already_read")
	read.FileHandles = handles[1:]
	files, err = a.ReadWorkspaceTemplateFiles(context.Background(), session.Session, read)
	if err != nil || len(files.Files) != 1 {
		t.Fatal(err)
	}
}

func TestGrantExpiryRegistrationMismatchAndClose(t *testing.T) {
	s, view := preparedFixture(t)
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	a, err := s.RegisterConsumer("consumer")
	if err != nil {
		t.Fatal(err)
	}
	request := ConfirmWorkspaceTemplateFileReadRequest{Consumer: "consumer", WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness, FileHandles: []string{view.PreparedFiles[0].Handle}}
	_, err = s.ConfirmForRegistration(context.Background(), "unknown", request)
	assertCode(t, err, "not_authorized")
	grant, err := s.ConfirmForRegistration(context.Background(), "consumer", request)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Minute)
	_, err = a.BeginWorkspaceTemplateFileRead(context.Background(), BeginWorkspaceTemplateFileReadRequest{Grant: grant.Grant, WorkspaceID: "workspace", InventoryID: view.InventoryID, Freshness: view.Freshness})
	assertCode(t, err, "not_authorized")
	if err = s.CloseConsumer(context.Background(), "consumer"); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmForRegistration(context.Background(), "consumer", request)
	assertCode(t, err, "not_authorized")
}
