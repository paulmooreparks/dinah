package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"studio/internal/agents"
	"studio/internal/applet"
	"studio/internal/codexagent"
	"testing"
	"time"
)

func handoffReaderFixture(t *testing.T) (*App, *Session, *foundationDispatchPeer, *appletChannel, *appletBridgeClient) {
	t.Helper()
	a, s, peer := foundationSwitchApplicationFixture(t)
	preview, err := a.PreviewSessionContinuation(s.ID(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", preview.Revision); err != nil {
		t.Fatal(err)
	}
	<-peer.dispatched
	close(peer.response)
	a.settings.CodexAppletApprovals = "allow"
	a.settings.AppletGrants = map[string][]string{s.Cwd(): {"dinah.chat/read-handoff@1"}}
	a.bridgeMu.Lock()
	bridge := a.appletBridge
	a.bridgeMu.Unlock()
	bridge.mu.Lock()
	var channel *appletChannel
	for _, c := range bridge.channels {
		if c.session == s.ID() && c.conn == peer {
			channel = c
		}
	}
	bridge.mu.Unlock()
	if channel == nil {
		t.Fatal("activated channel missing")
	}
	client, err := newAppletBridgeClient(bridge.endpoint, channel.token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.revokeAppletSession(s.ID()) })
	return a, s, peer, channel, client
}

func TestFoundationHandoffReaderMCPConsent(t *testing.T) {
	a, s, _, _, client := handoffReaderFixture(t)
	var err error
	wire := newAppletWire(t, func(string) (*appletBridgeClient, error) { return client, nil })
	wire.initialize()
	call := func(name string, args map[string]any) string {
		t.Helper()
		msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
		response := wire.handle(msg)
		var result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		}
		if err := json.Unmarshal(response["result"], &result); err != nil || result.IsError || len(result.Content) != 1 {
			t.Fatalf("MCP %s failed: %s", name, response["result"])
		}
		return result.Content[0].Text
	}
	const ref = "dinah.chat/read-handoff@1"
	discovery := call("applet_discover", map[string]any{"provider": "dinah.chat", "action": ref})
	if !strings.Contains(discovery, ref) {
		t.Fatal("authenticated MCP cannot discover the handoff reader")
	}
	registry, err := a.appletRegistry()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := registry.Digest(ref)
	if err != nil {
		t.Fatal(err)
	}
	var inv AppletInvocation
	if err = json.Unmarshal([]byte(call("applet_invoke", map[string]any{"requestId": "invented-read", "action": ref, "inputJSON": `{"export":"full","length":8192}`, "digest": digest, "timeoutSeconds": 30})), &inv); err != nil {
		t.Fatal(err)
	}
	// The MCP response has completed, while the separately owned worker asks.
	var pending []map[string]any
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(time.Millisecond) {
		pending = a.permissions().Pending()
		if len(pending) > 0 {
			break
		}
	}
	if len(pending) != 1 {
		t.Fatal("workspace applet approval bypassed exact-file consent")
	}
	callJSON := pending[0]["toolCall"].(json.RawMessage)
	if !strings.Contains(string(callJSON), `"kind":"read"`) || !strings.Contains(string(callJSON), `"locations"`) {
		t.Fatal("missing structured permission context")
	}
	if !a.permissions().Answer(pending[0]["key"].(string), consentOnce) {
		t.Fatal("consent not answered")
	}
	result := awaitApplet(t, a, s.Cwd(), "chat", s.ID(), inv.ID, "done")
	if !strings.Contains(result.OutputJSON, "Invented opening task") {
		t.Fatal("approved current export was not read")
	}
	if len(result.OutputJSON) > 16<<10 {
		t.Fatal("encoded handoff response exceeded cap")
	}
	if _, err = client.call(context.Background(), appletBridgeRequest{Operation: "status", ID: inv.ID}); err != nil {
		t.Fatal(err)
	}
	for s.Working() {
		time.Sleep(time.Millisecond)
	}
	preview, err := a.PreviewSessionContinuation(s.ID(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", preview.Revision); err != nil {
		t.Fatal(err)
	}
	bridge := a.appletBridge
	bridge.mu.Lock()
	var current *appletChannel
	for _, c := range bridge.channels {
		if c.session == s.ID() {
			current = c
		}
	}
	bridge.mu.Unlock()
	if current == nil {
		t.Fatal("replacement channel missing")
	}
	next, err := newAppletBridgeClient(bridge.endpoint, current.token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = next.call(t.Context(), appletBridgeRequest{Operation: "status", ID: inv.ID}); err == nil {
		t.Fatal("new attachment accessed the old reader's cached result")
	}
}

func startTestHandoffRead(t *testing.T, a *App, client *appletBridgeClient, id, input string) AppletInvocation {
	t.Helper()
	registry, err := a.appletRegistry()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := registry.Digest("dinah.chat/read-handoff@1")
	if err != nil {
		t.Fatal(err)
	}
	body, err := client.call(t.Context(), appletBridgeRequest{Operation: "invoke", RequestID: id, Ref: "dinah.chat/read-handoff@1", InputJSON: input, Digest: digest, TimeoutSeconds: 30})
	if err != nil {
		t.Fatal(err)
	}
	var inv AppletInvocation
	if err = json.Unmarshal(body, &inv); err != nil {
		t.Fatal(err)
	}
	return inv
}
func handoffQuestion(t *testing.T, a *App) map[string]any {
	t.Helper()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(time.Millisecond) {
		if q := a.permissions().Pending(); len(q) > 0 {
			return q[0]
		}
	}
	t.Fatal("no exact-file question")
	return nil
}

func TestFoundationHandoffReaderDenialOpensNoFile(t *testing.T) {
	a, s, _, _, client := handoffReaderFixture(t)
	session, generation := s.ProviderRunAttachment()
	path, err := a.foundation.ActiveHandoffPath(t.Context(), s.ID(), session, generation)
	if err != nil {
		t.Fatal(err)
	}
	// Metadata-only resolution must still reach consent when the file is absent.
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	inv := startTestHandoffRead(t, a, client, "deny", `{"query":"Invented"}`)
	q := handoffQuestion(t, a)
	encoded, _ := json.Marshal(q["options"])
	if strings.Contains(string(encoded), "allow_always") {
		t.Fatal("persistent approval offered")
	}
	a.permissions().Answer(q["key"].(string), consentRefuse)
	result := awaitApplet(t, a, s.Cwd(), "chat", s.ID(), inv.ID, "failed")
	if result.Error != errRefused.Error() || result.OutputJSON != "" {
		t.Fatal("denial did not precede filesystem access")
	}
}

func TestFoundationHandoffReaderRevokedAsConsentCompletes(t *testing.T) {
	a, s, _, channel, client := handoffReaderFixture(t)
	inv := startTestHandoffRead(t, a, client, "consent-completion", `{}`)
	q := handoffQuestion(t, a)
	// Hold the post-consent application check until revocation has completed.
	a.mu.Lock()
	answered := a.permissions().Answer(q["key"].(string), consentOnce)
	channel.cancel()
	a.mu.Unlock()
	if !answered {
		t.Fatal("consent did not complete")
	}
	result := awaitApplet(t, a, s.Cwd(), "chat", s.ID(), inv.ID, "cancelled")
	if result.OutputJSON != "" || len(a.permissions().Pending()) != 0 {
		t.Fatal("revoked consent retained a result or pending question")
	}
}

func TestFoundationHandoffReaderRevocationCancelsConsent(t *testing.T) {
	for _, transition := range []string{"close", "disconnect", "delete", "erase", "switch", "retired-switch", "replacement"} {
		t.Run(transition, func(t *testing.T) {
			a, s, peer, _, client := handoffReaderFixture(t)
			inv := startTestHandoffRead(t, a, client, "cancel", `{}`)
			q := handoffQuestion(t, a)
			switch transition {
			case "close":
				a.revokeAppletSession(s.ID())
			case "disconnect":
				a.revokeAppletChannels(peer)
			case "delete":
				// The chat is working, so Delete is refused with a sentence and disturbs
				// nothing: the question is still pending. The session is then revoked. The run that
				// the fixture started may end just before Delete is pressed, and a chat that is not
				// working is moved to the Recycle Bin, so that outcome is accepted only when the chat
				// is no longer working.
				err := a.RemoveChat(s.ID())
				if err == nil && s.Working() || err != nil && !strings.Contains(err.Error(), "Wait for this chat") {
					t.Fatalf("a working chat was not refused: %v", err)
				}
				if err != nil && len(a.permissions().Pending()) != 1 {
					t.Fatal("a refused deletion disturbed the pending question")
				}
				a.revokeAppletSession(s.ID())
			case "erase":
				// The erasure beneath Delete Chat leaves the pending question to the revocation that
				// follows.
				if err := a.foundationRemoveChat(s.ID()); err != nil {
					t.Fatal(err)
				}
			case "switch", "retired-switch":
				if transition == "retired-switch" {
					a.appletHost.Invalidate()
					if _, err := a.appletHost.Broker(); err != nil {
						t.Fatal(err)
					}
				}
				// Fail allocation after cancelling old reads. The original channel
				// stays authenticated, and no cancelled read retries itself.
				peer.newErr = context.DeadlineExceeded
				for s.Working() {
					time.Sleep(time.Millisecond)
				}
				preview, err := a.PreviewSessionContinuation(s.ID(), "codex")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", preview.Revision); err == nil {
					t.Fatal("allocation control did not fail")
				}
				if _, err = client.call(t.Context(), appletBridgeRequest{Operation: "discover", Provider: "dinah.chat"}); err != nil {
					t.Fatal("failed allocation revoked the source channel", err)
				}
			case "replacement":
				for s.Working() {
					time.Sleep(time.Millisecond)
				}
				preview, err := a.PreviewSessionContinuation(s.ID(), "codex")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", preview.Revision); err != nil {
					t.Fatal(err)
				}
				if _, err = client.call(t.Context(), appletBridgeRequest{Operation: "discover", Provider: "dinah.chat"}); err == nil {
					t.Fatal("replaced channel remained authenticated")
				}
			}
			result := awaitApplet(t, a, s.Cwd(), "chat", s.ID(), inv.ID, "cancelled")
			if result.OutputJSON != "" || a.permissions().Answer(q["key"].(string), consentOnce) {
				t.Fatal("cancelled consent retained authority")
			}
		})
	}
}

func TestFoundationHandoffReaderShutdownJoinsRetiredBroker(t *testing.T) {
	a, s, _, _, client := handoffReaderFixture(t)
	inv := startTestHandoffRead(t, a, client, "retired-shutdown", `{}`)
	handoffQuestion(t, a)
	old, err := a.appletHost.Broker()
	if err != nil {
		t.Fatal(err)
	}
	a.appletHost.Invalidate()
	current, err := a.appletHost.Broker()
	if err != nil || current == old {
		t.Fatal("broker did not retire", err)
	}
	done := make(chan struct{})
	go func() { a.closeAppletBridge(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not join reader consent")
	}
	if old.Executing() != 0 || current.Executing() != 0 || len(a.permissions().Pending()) != 0 {
		t.Fatal("reader outlived bridge shutdown")
	}
	v, err := old.Get(s.Cwd(), "chat", s.ID(), inv.ID)
	if err != nil || v.Status != "cancelled" || v.OutputJSON != "" {
		t.Fatal("shutdown left an active or readable result", err)
	}
}

func TestFoundationHandoffReaderActiveReadDrainsBeforeWriter(t *testing.T) {
	a, s, peer, channel, _ := handoffReaderFixture(t)
	ctx, err := a.handoffInvocationContext(*channel)
	if err != nil {
		t.Fatal(err)
	}
	ctx = applet.WithInvocation(ctx, applet.Invocation{Workspace: s.Cwd(), OwnerKind: "chat", OwnerID: s.ID(), ID: "active-read"})
	entered := make(chan struct{})
	readerDone := make(chan error, 1)
	var opened *os.File
	go func() {
		_, err := a.withHandoffAppletFile(ctx, func(f *os.File, _ int64) (agents.HandoffPage, error) {
			opened = f
			close(entered)
			<-ctx.Done()
			return agents.HandoffPage{}, ctx.Err()
		})
		readerDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("validated reader did not enter")
	}
	writerDone := make(chan struct{})
	go func() { release := s.WriteNativeAttachment(); release(); close(writerDone) }()
	select {
	case <-writerDone:
		t.Fatal("writer passed the active read lease")
	default:
	}
	a.revokeAppletChannels(peer)
	select {
	case err := <-readerDone:
		if err != context.Canceled {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("active reader did not cancel")
	}
	select {
	case <-writerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("writer did not join cancelled read")
	}
	if _, err := opened.ReadAt(make([]byte, 1), 0); !errors.Is(err, os.ErrClosed) {
		t.Fatal("file outlived attachment read lease", err)
	}
}

func TestFoundationHandoffReaderSwitchingExcludesLateRegistration(t *testing.T) {
	a, s, _, channel, _ := handoffReaderFixture(t)
	ctx, err := a.handoffInvocationContext(*channel)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := a.appletRegistry()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := registry.Digest(handoffReadAction)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	done := make(chan error, 1)
	go func() {
		_, err := a.startHandoffInvocation(ctx, s.Cwd(), s.ID(), "abcdef0123456789", `{}`, digest, time.Now().Add(time.Minute))
		done <- err
	}()
	s.SetSwitching(true)
	a.mu.Unlock()
	a.cancelChatHandoffReads(s.Cwd(), s.ID())
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("late reader survived switch exclusion")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("late admission blocked")
	}
	if len(a.permissions().Pending()) != 0 {
		t.Fatal("late admission left a consent waiter")
	}
	s.SetSwitching(false)
}

func TestFoundationHandoffReaderBusyLeaseAndRevokedCompletion(t *testing.T) {
	a, s, _, channel, _ := handoffReaderFixture(t)
	ctx, err := a.handoffInvocationContext(*channel)
	if err != nil {
		t.Fatal(err)
	}
	ctx = applet.WithInvocation(ctx, applet.Invocation{Workspace: s.Cwd(), OwnerKind: "chat", OwnerID: s.ID(), ID: "invented"})
	unlock := s.WriteNativeAttachment()
	if _, err = a.readHandoffApplet(ctx, `{}`); err == nil || !strings.Contains(err.Error(), "busy") {
		unlock()
		t.Fatal("active writer was not refused as unavailable")
	}
	unlock()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = a.readHandoffApplet(cancelled, `{}`); err != context.Canceled {
		t.Fatal("revoked consent completion opened a file", err)
	}
	if release, ok := s.TryReadNativeAttachment(); !ok {
		t.Fatal("read refusal retained the lease")
	} else {
		release()
	}
}

func TestFoundationHandoffReaderNativeApprovalPolicyMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, provider string
		settings       Settings
		want           bool
	}{
		{"codex interactive", "codex", Settings{CodexApprovals: codexagent.ApprovalsAsk}, false},
		{"codex workspace", "codex", Settings{CodexApprovals: codexagent.ApprovalsWorkspace}, false},
		{"codex applets allow", "codex", Settings{CodexAppletApprovals: "allow"}, false},
		{"codex full", "codex", Settings{CodexApprovals: codexagent.ApprovalsFull}, true},
		{"codex applets all", "codex", Settings{CodexAppletApprovals: "all"}, true},
		{"claude all", "claude", Settings{Approvals: ApprovalsAll}, false},
		{"antigravity all", antigravityID, Settings{Approvals: ApprovalsAll}, true},
		{"ollama all", "ollama", Settings{Approvals: ApprovalsAll}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if handoffReaderUnattended(tc.provider, tc.settings) != tc.want {
				t.Fatal("native exact-file policy outcome changed")
			}
		})
	}
}
