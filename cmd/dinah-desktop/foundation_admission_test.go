package main

import (
	"context"
	"errors"
	"testing"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestFoundationProviderRegistrationValidatesStoredAndRuntimeAttachment(t *testing.T) {
	a, _ := providerTestApp(t)
	ctx := context.Background()
	root := t.TempDir()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a.foundation = store
	chat, err := store.CreateChat(ctx, foundation.Chat{ID: "admission-chat", Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	session := foundation.ProviderSession{ID: "attachment", ChatID: chat.ID, Provider: "fixture", NativeID: "native-distinct"}
	if err = store.AttachSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	s := newSessionState(&sessionSeed{ID: chat.ID, NativeID: session.NativeID, Provider: session.Provider, ProviderSessionID: session.ID}, sessionInitial{Open: true})
	a.runtime.PutConversationLocked(s.ID(), s)
	a.transcriptCapture().Initialize(s, false)
	calls := 0
	register := func() bool { calls++; return true }
	if ok, err := a.registerFoundationProviderRun(s, register); !ok || err != nil || calls != 1 {
		t.Fatal("current attachment was refused", ok, err, calls)
	}
	_, generation := s.ProviderRunAttachment()
	release := s.WriteNativeAttachment()
	s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: session.Provider, NativeID: session.NativeID, ProviderSessionID: session.ID, Generation: generation + 1})
	release()
	if ok, err := a.registerFoundationProviderRun(s, register); ok || !errors.Is(err, foundation.ErrSwitchChanged) || calls != 1 {
		t.Fatal("stale generation registered a runner", ok, err, calls)
	}
	release = s.WriteNativeAttachment()
	s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: session.Provider, NativeID: session.NativeID, ProviderSessionID: session.ID, Generation: generation})
	release()
	a.runtime.PutConversationLocked(s.ID(), newSessionState(&sessionSeed{ID: s.ID()}, sessionInitial{Open: true}))
	if ok, err := a.registerFoundationProviderRun(s, register); ok || !errors.Is(err, foundation.ErrSwitchChanged) || calls != 1 {
		t.Fatal("replaced runtime registered a runner", ok, err, calls)
	}
}
