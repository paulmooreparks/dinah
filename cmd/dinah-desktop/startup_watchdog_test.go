package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartupWatchdogNormalReadinessAndHeldMutex(t *testing.T) {
	p := &nativeStartupProbe{began: time.Now(), ready: &NativeStartupReport{UIStateReady: true, LayoutSettled: true}}
	var output []byte
	write := func(body []byte) { output = body }
	captureStartupStall(p, write)
	if output != nil {
		t.Fatal("normal ready startup logged a stall")
	}
	p.ready = nil
	p.mu.Lock()
	captureStartupStall(p, write)
	p.mu.Unlock()
	if !bytes.Contains(output, []byte("goroutine")) || !bytes.Contains(output, []byte(`"probeMutexAvailable":false`)) {
		t.Fatal("held probe mutex prevented stack capture")
	}
}

func TestStartupWatchdogDistinguishesPublicationFromMemoryReadiness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipt.json")
	original := []byte(`{"ready":null}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	p := &nativeStartupProbe{path: path, began: time.Now(), ready: &NativeStartupReport{UIStateReady: true, LayoutSettled: true}}
	var output []byte
	captureStartupStall(p, func(body []byte) { output = body })
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, after) || !bytes.Contains(output, []byte("goroutine")) {
		t.Fatal("unpublished readiness was ignored or repaired", err)
	}
	if _, err = os.Stat(path + ".goroutines.txt"); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "ready": p.ready})
	os.WriteFile(path, body, 0600)
	output = nil
	captureStartupStall(p, func(body []byte) { output = body })
	if output != nil {
		t.Fatal("published readiness logged a stall")
	}
}

func TestNormalStartupProgressReportsWithoutReceipt(t *testing.T) {
	p := &nativeStartupProbe{began: time.Now(), phases: map[string]float64{}, calls: map[string]nativeStartupCall{}}
	a := &App{startupProgress: p}
	if err := a.ReportNativeStartup(NativeStartupReport{UIStateReady: true, LayoutSettled: true, StartScreenHidden: true, Visibility: "visible"}); err != nil {
		t.Fatal(err)
	}
	if p.ready == nil || p.path != "" || p.phases["nativeShellReady"] < 0 {
		t.Fatal("normal readiness was not retained in memory")
	}
}

func TestStartupWatchdogUsesExistingLogWhenRoutineLoggingIsOff(t *testing.T) {
	isolateWorkspaceSettings(t)
	t.Cleanup(func() { setLogLevel(LogProblems) })
	setLogLevel(LogOff)
	p := &nativeStartupProbe{began: time.Now(), phases: map[string]float64{}, calls: map[string]nativeStartupCall{}}
	captureStartupStall(p, logStartupStall)
	if !bytes.Contains([]byte(readLog(t)), []byte("goroutine")) {
		t.Fatal("startup stacks were dropped with routine logging disabled")
	}
}
