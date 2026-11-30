package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"

	"studio/internal/services"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
)

type preparationAppParticipant struct{ calls atomic.Int32 }

func (p *preparationAppParticipant) Shutdown(context.Context) error {
	if p.calls.Add(1) == 1 {
		return context.DeadlineExceeded
	}
	return nil
}

func TestPreparationAppRetainsConstructorCleanupForFreshRetry(t *testing.T) {
	if os.Getenv("DINAH_PREPARATION_COMPOSITION_CHILD") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(exe, "-test.run=^TestPreparationAppRetainsConstructorCleanupForFreshRetry$", "-test.count=1")
		cmd.Env = append(os.Environ(), "DINAH_PREPARATION_COMPOSITION_CHILD=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated composition: %v\n%s", err, output)
		}
		return
	}
	participant := &preparationAppParticipant{}
	var captured services.PreparationPorts
	services.RegisterPreparationWindow("prep-constructor-fixture", "Invented preparation", nil, func(ports services.PreparationPorts) (services.Service, services.Participant, error) {
		captured = ports
		return nil, participant, errors.New("invented constructor failure")
	})
	a := onComputer(t, t.TempDir())
	if err := a.startTaskServices(); err == nil {
		t.Fatal("constructor failure lost")
	}
	if a.taskServices.window == nil {
		t.Fatal("unfinished cleanup ownership discarded")
	}
	if participant.calls.Load() != 1 {
		t.Fatalf("constructor cleanup calls: %d", participant.calls.Load())
	}
	if _, err := captured.Files.BeginWorkspaceTemplateFileRead(context.Background(), templateprep.BeginWorkspaceTemplateFileReadRequest{}); !errors.Is(err, workspaceops.ErrNotAuthorized) {
		t.Fatalf("failed constructor retained admission: %v", err)
	}
	if !a.closeTaskServices() {
		t.Fatal("fresh cleanup retry failed")
	}
	if participant.calls.Load() != 2 {
		t.Fatalf("retry cleanup calls: %d", participant.calls.Load())
	}
	if !a.closeTaskServices() {
		t.Fatal("completed cleanup not idempotent")
	}
	if participant.calls.Load() != 2 {
		t.Fatal("participant disposed twice")
	}
}

func TestPreparationShutdownBeforeFirstCallPreventsNewAdmission(t *testing.T) {
	a := onComputer(t, t.TempDir())
	a.closeTemplatePreparationAdmission()
	if _, _, err := a.bindTemplatePreparation("late"); !errors.Is(err, workspaceops.ErrNotAuthorized) {
		t.Fatalf("late registration: %v", err)
	}
}
