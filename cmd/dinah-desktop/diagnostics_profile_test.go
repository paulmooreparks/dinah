package main

import (
	"context"
	"strings"
	"testing"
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

func TestDiagnosticProfileAdmission(t *testing.T) {
	a, _ := providerTestApp(t)
	if _, err := a.executeDiagnosticProfile(context.Background(), `{}`); err == nil {
		t.Fatal("missing invocation accepted")
	}
	for _, input := range []string{`{"maxChats":257}`, `{"top":21}`, `{"content":"PRIVATE"}`} {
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
