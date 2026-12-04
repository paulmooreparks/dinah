package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFoundationStorageTracePublishesAsyncEdgesOnlyWhenEnabled(t *testing.T) {
	progress := &nativeStartupProbe{began: time.Now(), phases: map[string]float64{}, calls: map[string]nativeStartupCall{}}
	a := &App{startupProgress: progress}
	called := 0
	a.traceFoundationStorageWork("storageResume", func() { called++ })
	if called != 1 || len(progress.phases) != 0 {
		t.Fatal("diagnostic storage phases ran without the opt-in probe")
	}
	probe := &nativeStartupProbe{path: filepath.Join(t.TempDir(), "receipt.json"), serviceTimings: true, began: time.Now(), phases: map[string]float64{"nativeShellReady": 12}, calls: map[string]nativeStartupCall{}}
	defer probe.close()
	a.nativeStartup = probe
	read := func() map[string]json.RawMessage {
		t.Helper()
		raw, err := os.ReadFile(probe.path)
		if err != nil {
			t.Fatal(err)
		}
		var receipt map[string]json.RawMessage
		if err = json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	a.traceFoundationStorageWork("storageResume", func() {
		called++
		var phases map[string]float64
		if err := json.Unmarshal(read()["phases"], &phases); err != nil {
			t.Fatal(err)
		}
		if _, ok := phases["storageResumeStarted"]; !ok {
			t.Fatal("asynchronous start was not published before work")
		}
		if _, ok := phases["storageResumeCompleted"]; ok {
			t.Fatal("incomplete work was marked completed")
		}
	})
	var phases map[string]float64
	var elapsed float64
	receipt := read()
	if err := json.Unmarshal(receipt["phases"], &phases); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(receipt["elapsedMs"], &elapsed); err != nil {
		t.Fatal(err)
	}
	end, ok := phases["storageResumeCompleted"]
	if called != 2 || !ok || end < phases["storageResumeStarted"] || elapsed != 12 || phases["nativeShellReady"] != 12 {
		t.Fatal("phase pairing changed work or the readiness endpoint", phases, elapsed)
	}
}
