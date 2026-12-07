package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

type foundationDispatchPeer struct {
	*testProviderConnection
	dispatched chan acp.PromptParams
	response   chan struct{}
	fail       error
}

func (p *foundationDispatchPeer) PromptWithDispatch(ctx context.Context, params acp.PromptParams, out any, sent func()) error {
	if p.fail != nil {
		return p.fail
	}
	p.dispatched <- params
	sent()
	select {
	case <-p.response:
		return p.Call(ctx, "session/prompt", params, out)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func foundationSwitchApplicationFixture(t *testing.T) (*App, *Session, *foundationDispatchPeer) {
	t.Helper()
	a, base := providerTestApp(t)
	root := t.TempDir()
	if err := foundation.InitFresh(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	a.foundation = store
	peer := &foundationDispatchPeer{testProviderConnection: base, dispatched: make(chan acp.PromptParams, 4), response: make(chan struct{})}
	t.Cleanup(func() {
		select {
		case <-peer.response:
		default:
			close(peer.response)
		}
		a.turnIO().Close(testWait)
	})
	base.newIDs = []string{"prepared-native", "reopened-native"}
	a.runtime.PutProviderLocked("codex", newTestProvider(peer, acp.InitializeResult{}))
	chat, err := store.CreateChat(t.Context(), foundation.Chat{ID: "stable-switch", Workspace: t.TempDir(), Title: "Invented stable switch"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AttachSession(t.Context(), foundation.ProviderSession{ID: "source-attachment", ChatID: chat.ID, Provider: "codex", NativeID: "source-native"}); err != nil {
		t.Fatal(err)
	}
	s := sessionhost.NewConversation(sessionhost.Identity{ID: chat.ID, Provider: "codex", NativeID: "source-native", ProviderSessionID: "source-attachment", Cwd: chat.Workspace, Title: chat.Title}, sessionhost.InitialActivity{Open: true}, false, false)
	a.runtime.PutConversationLocked(s.ID(), s)
	a.transcriptCapture().Initialize(s, false)
	if _, err = store.AppendMessage(t.Context(), foundation.MessageInput{ChatID: chat.ID, SessionID: "source-attachment", EventID: "task", Role: "you", Text: strings.NewReader("Invented opening task")}); err != nil {
		t.Fatal(err)
	}
	return a, s, peer
}

func TestFoundationProductionSwitchKeepsIdentityAndOwnedResponse(t *testing.T) {
	a, source, peer := foundationSwitchApplicationFixture(t)
	source.UpdateOptions([]acp.ConfigOption{{ID: "mode", Name: "Mode", Type: "select", CurrentValue: json.RawMessage(`"default"`), Options: json.RawMessage(`[{"value":"default","name":"Default"}]`)}})
	preview, err := a.PreviewSessionContinuation(source.ID(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Facts.NotCarried) != 1 || preview.Facts.NotCarried[0].Value != "Default" {
		t.Fatal("confirmation lost the provider's setting label")
	}
	result, err := a.ContinueSessionWithProvider(source.ID(), "codex", preview.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if result.Session.ID != source.ID() || a.session(source.ID()) != source || source.NativeID() != "prepared-native" {
		t.Fatal("switch replaced the logical chat or missed native activation")
	}
	select {
	case prompt := <-peer.dispatched:
		if prompt.SessionID != "prepared-native" {
			t.Fatal("stable ID sent to provider")
		}
		links := 0
		var currentPath, brief string
		for _, block := range prompt.Prompt {
			if block.Type == "resource_link" {
				links++
				u, err := url.Parse(block.URI)
				if err != nil {
					t.Fatal(err)
				}
				currentPath = u.Path
				if len(currentPath) > 2 && currentPath[0] == '/' && currentPath[2] == ':' {
					currentPath = currentPath[1:]
				}
			}
			if strings.HasPrefix(block.Text, "[Dinah Conversation Handoff]") {
				brief = block.Text
			}
			if strings.Contains(block.Text, "Invented opening task") && len(block.Text) > foundation.HandoffBriefBytes {
				t.Fatal("history body embedded in prompt")
			}
		}
		if links != 1 {
			t.Fatal("handoff lacks one history resource", links)
		}
		quoted, _ := json.Marshal(currentPath)
		if brief == "" || !strings.Contains(brief, string(quoted)) || !strings.Contains(brief, "file-reading tool") || !strings.Contains(brief, "Structured read/search requests must be confined to that same file") {
			t.Fatal("actual handoff text lacks current resource path/instruction")
		}
	default:
		t.Fatal("switch returned before dispatch")
	}
	if !source.Working() {
		t.Fatal("response runner was released before response")
	}
	close(peer.response)
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	if err = source.WaitProviderRuns(ctx); err != nil {
		t.Fatal(err)
	}
	chat, err := a.foundation.Chat(ctx, source.ID())
	if err != nil || chat.Generation != 2 {
		t.Fatal("durable generation not activated", err)
	}
	if source.Switching() {
		t.Fatal("switch gate retained after dispatch")
	}
}

func TestFoundationProductionMissingNativeUsesFileHandoff(t *testing.T) {
	a, s, peer := foundationSwitchApplicationFixture(t)
	peer.resumeErr = &acp.Error{Code: acp.CodeResourceNotFound, Message: "invented session no longer exists"}
	caps := acp.AgentCapabilities{LoadSession: true}
	caps.SessionCapabilities.Resume = &struct{}{}
	a.runtime.PutProviderLocked("codex", newTestProvider(peer, acp.InitializeResult{AgentCapabilities: caps}))
	a.runtime.RemoveConversationLocked(s.ID())
	info, err := a.OpenSessionAt(s.Cwd(), s.ID())
	if err != nil || info.ID != s.ID() {
		t.Fatal("stored chat did not reopen in place", err)
	}
	if live := a.session(s.ID()); live == nil || live.BusID() != s.ID() {
		t.Fatal("reopened foundation chat did not retain its stable bus identity")
	}
	select {
	case prompt := <-peer.dispatched:
		if prompt.SessionID != "prepared-native" {
			t.Fatal("reopen reused old native session")
		}
	default:
		t.Fatal("reopen did not submit handoff")
	}
	for _, call := range peer.calls.Snapshot() {
		if call.method == "session/load" {
			t.Fatal("missing native resume was retried with load")
		}
	}
}

func TestFoundationProductionUnknownSubmissionKeepsTargetWithoutResend(t *testing.T) {
	a, s, peer := foundationSwitchApplicationFixture(t)
	peer.fail = errors.New("invented uncertain transport failure")
	p, err := a.PreviewSessionContinuation(s.ID(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", p.Revision); err == nil {
		t.Fatal("uncertain first send reported success")
	}
	chat, err := a.foundation.Chat(t.Context(), s.ID())
	if err != nil {
		t.Fatal(err)
	}
	if chat.Generation != 2 || s.NativeID() != "prepared-native" {
		t.Fatal("failed first send rolled back committed target")
	}
	current, err := a.foundation.Session(t.Context(), chat.ActiveSessionID)
	if err != nil || current.NativeID != "prepared-native" {
		t.Fatal("committed target was not retained", err)
	}
	if s.Switching() {
		t.Fatal("failed first send retained operation gate")
	}
	status, err := a.foundation.SwitchOutcome(t.Context(), s.ID())
	if err != nil || status != foundation.SwitchSendUnknown {
		t.Fatal("uncertain submission status lost", status, err)
	}
	a.runtime.RemoveConversationLocked(s.ID())
	before := len(peer.calls.Snapshot())
	if _, err = a.OpenSessionAt(s.Cwd(), s.ID()); err == nil {
		t.Fatal("ordinary reopen retried an uncertain handoff")
	}
	if len(peer.calls.Snapshot()) != before {
		t.Fatal("uncertain reopen contacted provider")
	}
}

func TestFoundationProductionSwitchRejectsStalePreviewAndFailedAllocation(t *testing.T) {
	a, s, peer := foundationSwitchApplicationFixture(t)
	p, err := a.PreviewSessionContinuation(s.ID(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", "stale"); err == nil {
		t.Fatal("stale review accepted")
	}
	peer.newErr = errors.New("invented allocation refusal")
	_, err = a.ContinueSessionWithProvider(s.ID(), "codex", p.Revision)
	if err == nil {
		t.Fatal("allocation failure ignored")
	}
	if s.NativeID() != "source-native" || s.Switching() {
		t.Fatal("failed target disturbed source")
	}
	select {
	case <-peer.dispatched:
		t.Fatal("failed allocation sent prompt")
	case <-time.After(10 * time.Millisecond):
	}
}

func TestFoundationProductionSwitchJoinsAdmittedHandler(t *testing.T) {
	a, s, _ := foundationSwitchApplicationFixture(t)
	_, releaseHandler, ok := a.foundationAcquireIncoming(a.sessionConn(s), s.NativeID())
	if !ok {
		t.Fatal("source handler was not admitted")
	}
	defer func() {
		if releaseHandler != nil {
			releaseHandler()
		}
	}()
	host, release := a.foundationSwitchHost(t.Context(), s.ID(), nil, nil, true, nil)
	defer release()
	entered := make(chan struct{})
	export := make(chan struct{}, 1)
	originalEnd, originalExport := host.EndTurn, host.WriteExport
	host.EndTurn = func(ctx context.Context, c foundation.Chat, cancel bool) (func(), error) {
		close(entered)
		return originalEnd(ctx, c, cancel)
	}
	host.WriteExport = func(ctx context.Context, c foundation.Chat, n int64, w io.Writer) error {
		export <- struct{}{}
		return originalExport(ctx, c, n, w)
	}
	done := make(chan error, 1)
	go func() {
		_, err := a.foundation.Switch(t.Context(), foundation.SwitchRequest{ChatID: s.ID(), Provider: "codex", ExpectedGeneration: 1}, host)
		done <- err
	}()
	<-entered
	select {
	case <-export:
		t.Fatal("export crossed an admitted handler")
	case err := <-done:
		t.Fatal("switch did not await handler", err)
	case <-time.After(25 * time.Millisecond):
	}
	releaseHandler()
	releaseHandler = nil
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(testWait):
		t.Fatal("switch did not finish after handler release")
	}
}

func TestFoundationReopenOptionKeepsOtherSettings(t *testing.T) {
	a, s, peer := foundationSwitchApplicationFixture(t)
	mode := acp.ConfigOption{ID: "mode", Category: "mode", Type: "select", CurrentValue: json.RawMessage(`"safe"`), Options: json.RawMessage(`[{"value":"safe","name":"Safe"}]`)}
	peer.options = append(peer.options, mode)
	s.UpdateOptions(peer.options)
	info, err := a.foundationReopenWith(s.Cwd(), s.ID(), "model", json.RawMessage(`"changed"`))
	if err != nil {
		t.Fatal(err)
	}
	if info.ID != s.ID() || a.session(s.ID()) != s {
		t.Fatal("reopen changed the logical chat")
	}
	values := map[string]string{}
	for _, o := range s.Options() {
		var v string
		_ = json.Unmarshal(o.CurrentValue, &v)
		values[o.ID] = v
	}
	if values["model"] != "changed" || values["mode"] != "safe" {
		t.Fatalf("options=%v", values)
	}
	close(peer.response)
}
