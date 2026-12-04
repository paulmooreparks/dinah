package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartupPhasesUseProductionLogWithoutDiagnosticFlags(t *testing.T) {
	isolateWorkspaceSettings(t)
	t.Setenv(product.EnvPrefix+"NATIVE_STARTUP_PROBE", "")
	t.Setenv(product.EnvPrefix+"STARTUP_SERVICE_TIMINGS", "")
	setLogLevel(LogOff)
	openAppLog()
	t.Cleanup(func() { closeAppLog(); setLogLevel(LogProblems) })
	p := &nativeStartupProbe{began: time.Now(), phaseLogs: true, path: filepath.Join(t.TempDir(), "receipt.json"), phases: map[string]float64{}, calls: map[string]nativeStartupCall{}}
	a := &App{startupProgress: p}
	p.mark("appConstructionStarted")
	p.mark("appConstructed")
	p.mark("appConstructed")
	p.mark("nativeHostStartupEntered")
	p.mark("shellListening")
	finish := a.timeFoundationService("Fixture")
	finish()
	a.runFoundationService("Worker", func() {})
	a.traceFoundationStorageWork("storageResume", func() {})
	a.foundationServices.close()
	closeAppLog()
	got := readLog(t)
	for _, phase := range []string{"appConstructionStarted", "appConstructed", "nativeHostStartupEntered", "shellListening", "serviceFixtureStarted", "serviceFixtureCompleted", "serviceWorkerStarted", "serviceWorkerCompleted", "storageResumeStarted", "storageResumeCompleted"} {
		if strings.Count(got, "phase="+phase+" ") != 1 {
			t.Fatalf("missing or duplicate phase %s in flushed log: %s", phase, got)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 5 || fields[1] != "INFO" || fields[2] != "[startup]" || !strings.HasPrefix(fields[3], "phase=") || !strings.HasPrefix(fields[4], "elapsedMs=") {
			t.Fatalf("unexpected startup log payload: %s", line)
		}
	}
	if _, err := os.Stat(p.path); !os.IsNotExist(err) {
		t.Fatalf("ordinary logging created a diagnostic receipt: %v", err)
	}
	p.mark("afterShutdown")
	if readLog(t) != got {
		t.Fatal("late phase reopened the closed log")
	}
}
