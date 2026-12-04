package main

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/bus"
)

type foundationStartupPeer struct {
	*testProviderConnection
	dispatched chan acp.PromptParams
	response   chan struct{}
}

func (p *foundationStartupPeer) Call(ctx context.Context, method string, params any, out any) error {
	if method == "session/prompt" {
		p.dispatched <- params.(acp.PromptParams)
		select {
		case <-p.response:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return p.testProviderConnection.Call(ctx, method, params, out)
}

func TestFoundationShellStartupDeliversAddressedBusPrompt(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	base := newTestProviderConnection()
	peer := &foundationStartupPeer{testProviderConnection: base, dispatched: make(chan acp.PromptParams, 8), response: make(chan struct{})}
	provider := newTestProvider(peer, acp.InitializeResult{})
	a.runtime.PutProviderLocked("codex", provider)
	go a.lifecycle().Watch("codex", provider)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var hold atomic.Bool
	entered, release := make(chan struct{}, 1), make(chan struct{})
	changes := make(chan struct{}, 16)
	a.sink = func(name string, _ any) {
		if name != "bus:changed" {
			return
		}
		select {
		case changes <- struct{}{}:
		default:
		}
		if hold.Load() {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
		}
	}
	stopped := false
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
		select {
		case <-peer.response:
		default:
			close(peer.response)
		}
		if !stopped {
			a.stopFoundation(ctx)
		}
	}()
	a.startup(ctx)
	ws := t.TempDir()
	if _, err := a.SetWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	info, err := a.CreateNamedChat(ws, "codex", "", "Invented startup recipient")
	if err != nil {
		t.Fatal(err)
	}
	a.ChatWindows([]string{info.ID})
	const marker = "INVENTED-STARTUP-WATCHER-ADDRESSED"
	if err := a.busHost().With(func(b *bus.Bus) error {
		_, err := b.Send(ctx, bus.Sender{}, info.ID, marker, nil, 0)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Opening the bus and building the shell must not start its deferred watcher.
	select {
	case <-peer.dispatched:
		t.Fatal("dispatch preceded shell readiness")
	case <-changes:
		t.Fatal("watcher preceded shell readiness")
	case <-time.After(100 * time.Millisecond):
	}
	a.CompleteShellStartup()
	a.CompleteShellStartup()
	select {
	case prompt := <-peer.dispatched:
		if prompt.SessionID != a.session(info.ID).NativeID() {
			t.Fatal("dispatch lost native ownership")
		}
		found := false
		for _, block := range prompt.Prompt {
			found = found || strings.Contains(block.Text, marker)
		}
		if !found {
			t.Fatal("watcher dispatch omitted the addressed message")
		}
	case <-time.After(5 * time.Second):
		t.Logf("watcher changes=%d state=%+v", len(changes), a.session(info.ID).State())
		t.Fatal("real foundation startup did not deliver addressed message through watcher/admission")
	}
	close(peer.response)
	a.foundationServices.mu.Lock()
	owners := len(a.foundationServices.cleanup)
	a.foundationServices.mu.Unlock()
	if owners != 15 {
		t.Fatalf("deferred services started %d cleanup owners, want 15 after two shell-ready calls", owners)
	}
	// Hold a real subsequent watcher round and require owned shutdown to join it.
	hold.Store(true)
	if err := a.busHost().With(func(b *bus.Bus) error { _, err := b.LabelWorkspace(ctx, ws, "Invented changed label"); return err }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not enter shutdown barrier")
	}
	done := make(chan struct{})
	go func() { a.stopFoundation(ctx); close(done) }()
	select {
	case <-done:
		t.Fatal("shutdown did not join active watcher round")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
		stopped = true
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not join after watcher release")
	}
	select {
	case <-peer.dispatched:
		t.Fatal("one addressed message dispatched more than once")
	default:
	}
}
