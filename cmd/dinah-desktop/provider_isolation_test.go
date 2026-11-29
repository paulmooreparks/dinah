package main

import (
	"studio/internal/sessionhost"
	"testing"
)

func TestProviderModulesStayIsolatedDuringFixtureCleanup(t *testing.T) {
	a, _ := providerTestApp(t)
	s := sessionhost.NewConversation(sessionhost.Identity{ID: "invented", Provider: "codex"}, sessionhost.InitialActivity{}, false, false)
	started, stop, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		close(started)
		for {
			select {
			case <-stop:
				return
			default:
				a.contextOf(s)
			}
		}
	}()
	<-started
	defer func() { close(stop); <-done }()
	for range 20 {
		t.Run("fixture", func(t *testing.T) { withContextModule(t, a, "codex") })
	}
}

func TestAppsOwnMutableProviderModuleObjects(t *testing.T) {
	a, b := &App{}, &App{}
	left, right := a.providerModuleTable(), b.providerModuleTable()
	for id, m := range left {
		other := right[id]
		if m.Judge != nil && m.Judge == other.Judge {
			t.Fatalf("%s shares Judge", id)
		}
		if m.Context != nil && m.Context == other.Context {
			t.Fatalf("%s shares Context", id)
		}
		if m.Adapter != nil && m.Adapter == other.Adapter {
			t.Fatalf("%s shares Adapter", id)
		}
		if m.Asking != nil && m.Asking == other.Asking {
			t.Fatalf("%s shares Asking", id)
		}
	}
	old := right["ollama"].Judge.Note
	left["ollama"].Judge.Note = "invented override"
	if right["ollama"].Judge.Note != old || providerModules["ollama"].Judge.Note != old {
		t.Fatal("App override escaped to another registry")
	}
}
