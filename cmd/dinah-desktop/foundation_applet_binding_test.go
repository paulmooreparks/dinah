package main

import (
	"studio/internal/acp"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
	"testing"
)

func TestFoundationPreparedTransportRejectsReplacementConnection(t *testing.T) {
	a := &App{foundation: &foundation.Store{}}
	allocated, replacement := newTestProviderConnection(), newTestProviderConnection()
	a.runtime.PutProviderLocked("fixture", newTestProvider(replacement, acp.InitializeResult{}))
	s := newSessionState(&sessionSeed{ID: "stable-connection", Provider: "fixture"}, sessionInitial{Open: true})
	release := s.WriteNativeAttachment()
	s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: "fixture", NativeID: "allocated-native", ProviderSessionID: "target-attachment", Generation: 2, Connection: allocated})
	release()
	a.runtime.PutConversationLocked(s.ID(), s)
	if a.sessionConn(s) != allocated {
		t.Fatal("native address was sent through replacement provider connection")
	}
	if _, lease, ok := a.foundationAcquireIncoming(replacement, "allocated-native"); ok {
		lease()
		t.Fatal("replacement connection entered the allocated attachment")
	}
	if id, lease, ok := a.foundationAcquireIncoming(allocated, "allocated-native"); !ok || id != s.ID() {
		t.Fatal("allocating connection lost its attachment")
	} else {
		lease()
	}
}

func TestFoundationPreparedAppletBindingPreservesSourceUntilActivation(t *testing.T) {
	isolateWorkspaceSettings(t)
	a := &App{}
	old := &appletChannel{token: "old", session: "stable", bound: true, drawing: &diagramChannel{}}
	target := &appletChannel{token: "target", drawing: &diagramChannel{}}
	b := &appletBridgeServer{channels: map[string]*appletChannel{"old": old, "target": target}}
	a.appletBridge = b
	p, err := a.prepareAppletBinding(target, "stable")
	if err != nil {
		t.Fatal(err)
	}
	if !old.bound || target.bound || b.channels[old.token] != old {
		p.release()
		t.Fatal("preparation retired the source or bound the target")
	}
	if b.mu.TryLock() {
		b.mu.Unlock()
		p.release()
		t.Fatal("prepared authority was not pinned")
	}
	p.release()
	if b.channels[old.token] != old || target.bound {
		t.Fatal("failed operation changed source authority")
	}
	p, err = a.prepareAppletBinding(target, "stable")
	if err != nil {
		t.Fatal(err)
	}
	p.activate()
	p.release()
	if b.channels[old.token] != nil || b.channels[target.token] != target || !target.bound || target.session != "stable" || !old.drawing.closed {
		t.Fatal("activation did not publish only the prepared target")
	}
	if !b.mu.TryLock() {
		t.Fatal("activation retained the bridge lease")
	}
	b.mu.Unlock()
}

func TestFoundationPreparedAppletBindingRefusesExpiredTarget(t *testing.T) {
	a := &App{appletBridge: &appletBridgeServer{channels: map[string]*appletChannel{}}}
	if p, err := a.prepareAppletBinding(&appletChannel{token: "expired"}, "stable"); err == nil || p != nil {
		t.Fatal("expired channel was prepared")
	}
	if !a.appletBridge.mu.TryLock() {
		t.Fatal("failed validation retained bridge lock")
	}
	a.appletBridge.mu.Unlock()
}
