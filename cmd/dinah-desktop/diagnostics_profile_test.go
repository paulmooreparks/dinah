package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"studio/internal/sessionhost"
)

func TestDiagnosticProfileEnvelopePrivacy(t *testing.T) {
	a, _ := providerTestApp(t)
	a.sink = func(name string, data any) {
		if name != "page:ask" {
			return
		}
		ask := data.(map[string]any)
		args := ask["args"].(map[string]any)
		if args["operation"] != "chat-residency" {
			t.Errorf("unexpected operation %v", args)
		}
		go a.AnswerPage(ask["id"].(string), `{"state":"measured","utc":"2026-12-01T00:00:00Z","schemaVersion":1,"truncated":false,"chats":[{"sessionId":"PRIVATE-SESSION","built":true,"currentlyVisible":true,"buildReason":"user-exposure","builtAtUTC":"","connectedRows":1,"connectedToolRows":0,"elements":2}]}`, "")
	}
	out, err := a.executeDiagnosticProfile(diagnosticContext(), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.OutputJSON, "PRIVATE-SESSION") || !strings.Contains(out.OutputJSON, `"state":"measured"`) {
		t.Fatal(out.OutputJSON)
	}
	if len(a.PendingPageAsks()) != 0 {
		t.Fatal("page request retained")
	}
	if privateDiagnosticID("same") != privateDiagnosticID("same") || privateDiagnosticID("same") == privateDiagnosticID("other") {
		t.Fatal("identifier join failed")
	}
}

func TestDiagnosticProfileAllocationBudget(t *testing.T) {
	const childFlag = "DINAH_TEST_PROFILE_ALLOCATION_CHILD"
	if os.Getenv(childFlag) != "1" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDiagnosticProfileAllocationBudget$", "-test.v=true")
		cmd.Env = append(os.Environ(), childFlag+"=1")
		output, err := cmd.CombinedOutput()
		t.Logf("isolated allocation test:\n%s", output)
		if err != nil {
			t.Fatalf("isolated allocation test failed: %v", err)
		}
		return
	}

	a, _ := providerTestApp(t)
	dir := t.TempDir()
	capture := sessionhost.NewTranscriptCapture(new(sync.Mutex), sessionhost.TranscriptCaptureHost{
		StateDir: func() string { return dir }, VisibleText: func(s string) string { return s }, RedactText: func(s string) string { return s },
	})
	for i := 0; i < 38; i++ {
		id := fmt.Sprintf("allocation-fixture-%d", i)
		c := sessionhost.NewConversation(sessionhost.Identity{ID: id, Provider: "devin", Cwd: dir}, sessionhost.InitialActivity{Open: i < 20, Working: i < 5}, false, false)
		capture.Initialize(c, false)
		for row := 0; row < 100; row++ {
			capture.RecordMessage(c, "agent", fmt.Sprintf("Invented row %d %s", row, strings.Repeat("payload ", 128)), false, false)
		}
		a.runtime.PutConversationLocked(id, c)
	}
	a.sink = func(name string, data any) {
		if name == "page:ask" {
			go a.AnswerPage(data.(map[string]any)["id"].(string), `{"state":"partial","utc":"2026-12-01T00:00:00Z","schemaVersion":1,"truncated":false,"chats":[]}`, "")
		}
	}
	for _, input := range []string{`{"top":10,"maxChats":64}`, `{"top":10,"maxChats":64,"captureSeconds":10}`} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		result, err := a.executeDiagnosticProfile(diagnosticContext(), input)
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(input, "captureSeconds") {
			var report struct {
				Window *struct {
					Delta bool `json:"delta"`
				} `json:"window"`
				Mutex struct {
					State string `json:"state"`
				} `json:"mutex"`
				Block struct {
					State string `json:"state"`
				} `json:"block"`
			}
			if err := json.Unmarshal([]byte(result.OutputJSON), &report); err != nil {
				t.Fatal(err)
			}
			if report.Window == nil || !report.Window.Delta || report.Mutex.State != "measured" || report.Block.State != "measured" {
				t.Fatalf("runtime capture unavailable: %s", result.OutputJSON)
			}
		}

		allocated := after.TotalAlloc - before.TotalAlloc
		t.Logf("38 chats, 20 open, 5 working, request %s: process TotalAlloc delta = %d bytes; fixture allocation excluded; no forced GC", input, allocated)
		if allocated > 16<<20 {
			t.Fatalf("action exceeded 16 MiB fixture allocation budget: %d", allocated)
		}
	}

}

func TestDiagnosticProfileAdmission(t *testing.T) {
	a, _ := providerTestApp(t)
	if _, err := a.executeDiagnosticProfile(context.Background(), `{}`); err == nil {
		t.Fatal("missing invocation accepted")
	}
	for _, input := range []string{`{"captureSeconds":9}`, `{"captureSeconds":121}`, `{"maxChats":257}`, `{"top":21}`, `{"content":"PRIVATE"}`} {
		if _, err := a.executeDiagnosticProfile(diagnosticContext(), input); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
	ctx, cancel := context.WithCancel(diagnosticContext())
	cancel()
	if _, err := a.executeDiagnosticProfile(ctx, `{}`); err == nil {
		t.Fatal("cancelled invocation accepted")
	}
}
