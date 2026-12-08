package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
)

func TestFoundationReopenRetainsNativeIdentity(t *testing.T) {
	for _, tc := range []struct{ provider, method string }{
		{"claude", "session/resume"},
		{"codex", "session/load"},
		{"antigravity", "session/resume"},
		{"antigravity", "session/load"},
	} {
		t.Run(tc.provider+tc.method, func(t *testing.T) {
			a, source, peer := foundationSwitchApplicationFixture(t)
			chat, err := a.foundation.Chat(t.Context(), source.ID())
			if err != nil {
				t.Fatal(err)
			}
			// The invented active attachment is changed only to select the adapter.
			// Codex's adapter advertises load, which calls documented thread/resume.
			if tc.provider != "codex" {
				// Use the public fixture allocation path to retain a valid attachment.
				chat, err = a.foundation.CreateChat(t.Context(), foundation.Chat{ID: "reopen-" + tc.provider, Workspace: source.Cwd(), Title: "Invented native reopen"})
				if err != nil {
					t.Fatal(err)
				}
				if err = a.foundation.AttachSession(t.Context(), foundation.ProviderSession{ID: "reopen-attachment", ChatID: chat.ID, Provider: tc.provider, NativeID: "invented-native"}); err != nil {
					t.Fatal(err)
				}
				chat, err = a.foundation.Chat(t.Context(), chat.ID)
				if err != nil {
					t.Fatal(err)
				}
			}
			caps := acp.AgentCapabilities{LoadSession: true}
			if tc.method == "session/resume" {
				caps.SessionCapabilities.Resume = &struct{}{}
			}
			a.runtime.PutProviderLocked(tc.provider, newTestProvider(peer, acp.InitializeResult{AgentCapabilities: caps}))
			a.runtime.RemoveConversationLocked(chat.ID)
			info, err := a.OpenSessionAt(chat.Workspace, chat.ID)
			if err != nil {
				t.Fatal(err)
			}
			if info.ID != chat.ID {
				t.Fatal("logical chat changed")
			}
			after, err := a.foundation.Chat(t.Context(), chat.ID)
			if err != nil || after.ActiveSessionID != chat.ActiveSessionID || after.Generation != chat.Generation {
				t.Fatal("reopen replaced active attachment", after, err)
			}
			seen := 0
			for _, call := range peer.calls.Snapshot() {
				if call.method == "session/new" || call.method == "session/prompt" {
					t.Fatal("reopen allocated or prompted", call.method)
				}
				if call.method == tc.method {
					seen++
					data, err := json.Marshal(call.params)
					var params acp.LoadSessionParams
					if err != nil || json.Unmarshal(data, &params) != nil {
						t.Fatal("invalid reconnect parameters")
					}
					saved, err := a.foundation.Session(t.Context(), chat.ActiveSessionID)
					if err != nil || params.SessionID != saved.NativeID || params.Cwd != chat.Workspace {
						t.Fatal("reconnect used the wrong native identity or workspace", params, err)
					}
				}
			}
			if seen != 1 {
				t.Fatalf("native reconnect calls=%d, want 1", seen)
			}
			select {
			case <-peer.dispatched:
				t.Fatal("reopen submitted handoff")
			default:
			}
			live := a.session(chat.ID)
			attachment, generation := live.ProviderRunAttachment()
			if attachment != chat.ActiveSessionID || generation != chat.Generation || live.NativeConnection() != peer {
				t.Fatal("reopen lost attachment ownership")
			}
		})
	}
}

type failingFoundationReopenPeer struct {
	*foundationDispatchPeer
	reconnectErr error
	wait         <-chan struct{}
}

func (p *failingFoundationReopenPeer) Call(ctx context.Context, method string, params, out any) error {
	if method == "session/load" || method == "session/resume" {
		p.calls.Add(providerCall{method, params})
		if p.wait != nil {
			<-p.wait
		}
		return p.reconnectErr
	}
	return p.foundationDispatchPeer.Call(ctx, method, params, out)
}

func TestFoundationReopenFailureNeverAllocates(t *testing.T) {
	for _, kind := range []string{"transport", "timeout", "no-capability"} {
		t.Run(kind, func(t *testing.T) {
			a, s, base := foundationSwitchApplicationFixture(t)
			peer := &failingFoundationReopenPeer{foundationDispatchPeer: base, reconnectErr: errors.New("invented reconnect transport failure")}
			caps := acp.AgentCapabilities{LoadSession: kind != "no-capability"}
			if kind == "timeout" {
				wait := make(chan struct{})
				peer.wait = wait
				defer close(wait)
				a.sessionsLifecycle().LoadLimit = time.Millisecond
			}
			a.runtime.PutProviderLocked("codex", newTestProvider(peer, acp.InitializeResult{AgentCapabilities: caps}))
			a.runtime.RemoveConversationLocked(s.ID())
			if _, err := a.OpenSessionAt(s.Cwd(), s.ID()); err == nil {
				t.Fatal("failed reconnect reported success")
			}
			chat, err := a.foundation.Chat(t.Context(), s.ID())
			if err != nil || chat.ActiveSessionID != "source-attachment" || chat.Generation != 1 {
				t.Fatal("failed reconnect replaced native identity", chat, err)
			}
			for _, call := range peer.calls.Snapshot() {
				if call.method == "session/new" || call.method == "session/prompt" {
					t.Fatal("failed reconnect allocated or prompted")
				}
			}
			select {
			case <-peer.dispatched:
				t.Fatal("failed reconnect submitted handoff")
			default:
			}
		})
	}
}

func TestFoundationReopenCapturesTheNextTurn(t *testing.T) {
	a, source, peer := foundationSwitchApplicationFixture(t)
	a.runtime.PutProviderLocked("codex", newTestProvider(peer, acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
	a.runtime.RemoveConversationLocked(source.ID())
	if _, err := a.OpenSessionAt(source.Cwd(), source.ID()); err != nil {
		t.Fatal(err)
	}
	close(peer.response)
	if err := a.Send(source.ID(), "Invented request after native reconnect", nil, nil); err != nil {
		t.Fatal(err)
	}
	if !a.turnIO().Close(testWait) {
		t.Fatal("next turn did not finish")
	}
	prompted := false
	for _, call := range peer.calls.Snapshot() {
		if call.method == "session/prompt" {
			prompted = true
			if call.params.(acp.PromptParams).SessionID != "source-native" {
				t.Fatal("next turn targeted a replacement native session")
			}
		}
	}
	if !prompted {
		t.Fatal("next turn was not admitted")
	}
	page, err := a.foundation.ReadMessages(t.Context(), source.ID(), 0, 8)
	if err != nil {
		t.Fatal(err)
	}
	captured := 0
	for _, message := range page.Messages {
		if message.Text == "Invented request after native reconnect" {
			captured++
			if message.SessionID != "source-attachment" {
				t.Fatal("next turn was captured against a replacement attachment")
			}
		}
	}
	if captured != 1 {
		t.Fatalf("captured next request %d times, want 1", captured)
	}
}

func TestFoundationReopenWithNullSavedOptions(t *testing.T) {
	a, source, peer := foundationSwitchApplicationFixture(t)
	if err := a.foundation.SetSessionOptions(t.Context(), source.ID(), source.ProviderSessionID(), "", json.RawMessage("null")); err != nil {
		t.Fatal(err)
	}
	a.runtime.PutProviderLocked("codex", newTestProvider(peer, acp.InitializeResult{AgentCapabilities: acp.AgentCapabilities{LoadSession: true}}))
	a.runtime.RemoveConversationLocked(source.ID())
	if _, err := a.OpenSessionAt(source.Cwd(), source.ID()); err != nil {
		t.Fatal(err)
	}
	attached, err := a.foundation.Session(t.Context(), source.ProviderSessionID())
	if err != nil {
		t.Fatal(err)
	}
	var options map[string]json.RawMessage
	if err = json.Unmarshal(attached.Options, &options); err != nil || len(options) == 0 {
		t.Fatalf("reopen saved options %s: %v", attached.Options, err)
	}
}
