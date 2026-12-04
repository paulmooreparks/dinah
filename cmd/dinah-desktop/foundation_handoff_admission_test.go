package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestFoundationControlledHandoffCurrentAttachmentIsNotDeletion(t *testing.T) {
	a, s, _ := foundationSwitchApplicationFixture(t)
	s.SetSwitching(true)
	defer s.SetSwitching(false)
	if _, err := a.foundation.Chat(t.Context(), s.ID()); err != nil {
		t.Fatal("fixture is not an available durable chat", err)
	}
	if err := a.beginNativePrompt(t.Context(), s); err != nil {
		t.Fatal("current admitted handoff was falsely refused", err)
	}
	admitted, err := a.registerFoundationProviderRun(s, func() bool { return s.AdmitProviderRun(nil) })
	if err != nil || admitted {
		t.Fatal("ordinary runner entered switching chat", admitted, err)
	}
}

func TestFoundationNativePromptRefusesStaleGeneration(t *testing.T) {
	a, s, peer := foundationSwitchApplicationFixture(t)
	release := s.WriteNativeAttachment()
	s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: s.Provider(), NativeID: s.NativeID(), ProviderSessionID: s.ProviderSessionID(), Generation: 2, Connection: peer})
	release()
	if err := a.beginNativePrompt(t.Context(), s); !errors.Is(err, foundation.ErrSwitchChanged) {
		t.Fatal("stale generation was allowed", err)
	}
}

func TestFoundationNativePromptRefusesReplacedConversationOwner(t *testing.T) {
	a, s, _ := foundationSwitchApplicationFixture(t)
	replacement := sessionhost.NewConversation(sessionhost.Identity{ID: s.ID(), Provider: s.Provider(), NativeID: s.NativeID(), ProviderSessionID: s.ProviderSessionID(), Cwd: s.Cwd()}, sessionhost.InitialActivity{Open: true}, false, false)
	a.transcriptCapture().Initialize(replacement, false)
	a.runtime.PutConversationLocked(s.ID(), replacement)
	if err := a.beginNativePrompt(t.Context(), s); !errors.Is(err, foundation.ErrSwitchChanged) {
		t.Fatal("replaced conversation retained submission authority", err)
	}
}

func TestFoundationNativePromptRefusesHistoricalAttachmentAtCurrentGeneration(t *testing.T) {
	a, s, peer := foundationSwitchApplicationFixture(t)
	p, err := a.PreviewSessionContinuation(s.ID(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.ContinueSessionWithProvider(s.ID(), "codex", p.Revision); err != nil {
		t.Fatal(err)
	}
	close(peer.response)
	if err = s.WaitProviderRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	chat, err := a.foundation.Chat(t.Context(), s.ID())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.foundation.Session(t.Context(), "source-attachment"); err != nil {
		t.Fatal("historical row missing from fixture", err)
	}
	release := s.WriteNativeAttachment()
	s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: "codex", NativeID: "source-native", ProviderSessionID: "source-attachment", Generation: chat.Generation, Connection: peer})
	release()
	if err = a.beginNativePrompt(t.Context(), s); !errors.Is(err, foundation.ErrSwitchChanged) {
		t.Fatal("historical session matched by native ID bypassed active attachment", err)
	}
}

func TestFoundationNativePromptRefusesDurableDeletionWithoutLiveFlag(t *testing.T) {
	a, store, root := openFoundationDeleteTestApp(t)
	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	_, generation := s.ProviderRunAttachment()
	if err = os.WriteFile(filepath.Join(root, "history-exports"), []byte("invented cleanup obstruction"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = store.DeleteChat(context.Background(), s.ID(), generation); err == nil {
		t.Fatal("fixture deletion unexpectedly completed")
	}
	s.SetSwitching(false)
	if err = a.beginNativePrompt(t.Context(), s); !errors.Is(err, foundation.ErrChatDeleting) {
		t.Fatal("durable deletion was not excluded", err)
	}
	called := false
	if _, err = a.registerFoundationProviderRun(s, func() bool { called = true; return true }); !errors.Is(err, foundation.ErrChatDeleting) || called {
		t.Fatal("deleted chat admitted a provider run", err)
	}
}
