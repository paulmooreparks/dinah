package claudeagent

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/acpprefix"
)

type dispatchTrace struct {
	mu sync.Mutex
	bytes.Buffer
}

func (w *dispatchTrace) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Buffer.Write(p)
}
func (w *dispatchTrace) snapshot() string { w.mu.Lock(); defer w.mu.Unlock(); return w.Buffer.String() }

func TestPromptDispatchPreservesClaudeWireSessionAndResource(t *testing.T) {
	testDispatchWireParity(t, "claude:", func(base *acp.Conn) dispatchPeer { return &Conn{Conn: base} })
}

func TestPromptDispatchPreservesSharedPrefixWireSessionAndResource(t *testing.T) {
	testDispatchWireParity(t, "antigravity:", func(base *acp.Conn) dispatchPeer { return &acpprefix.Conn{Conn: base, Prefix: "antigravity:"} })
}

type dispatchPeer interface {
	Call(context.Context, string, any, any) error
	PromptWithDispatch(context.Context, acp.PromptParams, any, func()) error
}

func testDispatchWireParity(t *testing.T, prefix string, wrap func(*acp.Conn) dispatchPeer) {
	t.Helper()
	t.Setenv("CLAUDEAGENT_FAKE", "1")
	for _, key := range credentialVariables {
		t.Setenv(key, "")
	}
	t.Setenv("KEEP_ME", "dispatch-fixture")
	trace := &dispatchTrace{}
	r := &recorder{}
	base, err := acp.Start(os.Args[0], nil, t.TempDir(), acpprefix.Handler{H: r, Prefix: prefix}, acp.Options{Trace: trace})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(base.Close)
	c := wrap(base)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err = c.Call(ctx, "initialize", acp.InitializeParams{ProtocolVersion: 1}, nil); err != nil {
		t.Fatal(err)
	}
	var session acp.NewSessionResult
	if err = c.Call(ctx, "session/new", map[string]any{"cwd": t.TempDir()}, &session); err != nil {
		t.Fatal(err)
	}
	resource := acp.ContentBlock{Type: "resource_link", URI: "file:///C:/Invented%20Workspace/history-%CE%B1%23.md", Name: "history-α#.md", MimeType: "text/markdown"}
	params := acp.PromptParams{SessionID: session.SessionID, Prompt: []acp.ContentBlock{{Type: "text", Text: "Read the attached invented history."}, resource}}
	var ordinary, owned acp.PromptResult
	if err = c.Call(ctx, "session/prompt", params, &ordinary); err != nil {
		t.Fatal(err)
	}
	var sent atomic.Int32
	if err = c.PromptWithDispatch(ctx, params, &owned, func() { sent.Add(1) }); err != nil {
		t.Fatal(err)
	}
	if sent.Load() != 1 || owned.StopReason != ordinary.StopReason {
		t.Fatal("dispatch changed completion or observer count")
	}
	var wire []acp.PromptParams
	for _, line := range strings.Split(trace.snapshot(), "\n") {
		start := strings.IndexByte(line, '{')
		if start < 0 {
			continue
		}
		var message struct {
			Method string           `json:"method"`
			Params acp.PromptParams `json:"params"`
		}
		if json.Unmarshal([]byte(line[start:]), &message) == nil && message.Method == "session/prompt" {
			wire = append(wire, message.Params)
		}
	}
	if len(wire) != 2 {
		t.Fatalf("expected ordinary and dispatch wire requests, got %d", len(wire))
	}
	if wire[0].SessionID != "abc" || wire[1].SessionID != "abc" {
		t.Fatalf("native session mismatch: ordinary=%q dispatched=%q", wire[0].SessionID, wire[1].SessionID)
	}
	if !reflect.DeepEqual(wire[0].Prompt, params.Prompt) || !reflect.DeepEqual(wire[1].Prompt, params.Prompt) {
		t.Fatal("session translation changed resource URI, name, MIME type or prompt bytes")
	}
}
