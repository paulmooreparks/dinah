package main

import (
	"encoding/json"
	"sync/atomic"
	"testing"

	"studio/internal/applet"
	"studio/internal/bus"
	"studio/internal/sessionhost"
)

// The original phase probes remain preserved in the pre-correction commit.
// These assertions now require the prompt-only status contract.
func TestProviderStatusProjectionNonPromptReasons(t *testing.T) {
	for _, kind := range []string{"reservation", "queue", "switch"} {
		t.Run(kind, func(t *testing.T) {
			a, ws, chats := askTestApp(t)
			c := chats["B"]
			var room bus.Room
			if err := a.busHost().With(func(b *bus.Bus) error {
				var err error
				room, err = b.CreateGroup(t.Context(), bus.Sender{}, "Invented status group", []string{"bus-chat-A", "bus-chat-B"})
				if err != nil {
					return err
				}
				_, err = b.SetLead(t.Context(), "bus-chat-B", "bus-chat-A")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "reservation":
				c.StartWork()
			case "queue":
				c.Enqueue(sessionhost.NewPrompt("Invented unsent request", nil))
			case "switch":
				c.SetSwitching(true)
			}
			// No StartTurn, runner or provider request exists in this fixture.
			states := map[string]string{}
			for _, e := range a.chatDirectory() {
				if e.SessionID == c.ID() {
					states["directory"] = e.Exec.State
				}
			}
			bundle, err := a.chatAppletBundle()
			if err != nil {
				t.Fatal(err)
			}
			registry, err := applet.New(bundle)
			if err != nil {
				t.Fatal(err)
			}
			res, err := registry.Execute(builtinTestContext(ws), chatFindAction, `{"name":"Chat B"}`)
			if err != nil {
				t.Fatal(err)
			}
			var found struct {
				Chats []chatDirectoryEntry `json:"chats"`
			}
			if err = json.Unmarshal([]byte(res.OutputJSON), &found); err != nil || len(found.Chats) != 1 {
				t.Fatal("find response", err, res.OutputJSON)
			}
			states["find"] = found.Chats[0].Exec.State
			if err = a.busHost().With(func(b *bus.Bus) error {
				for _, e := range a.busRoom(b, room).Members {
					if e.Chat == c.ID() {
						states["bus"] = e.Exec.State
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			team, err := a.Team("chat-A")
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range team.Members {
				if e.Chat == c.ID() {
					states["team"] = e.Exec.State
				}
			}
			for _, e := range a.ChatStates().Chats {
				if e.SessionID == c.ID() {
					states["publication"] = e.Exec.State
				}
			}
			if len(states) != 5 {
				t.Fatal("missing projection", states)
			}
			for surface, state := range states {
				if state != execIdle {
					t.Fatalf("%s changed behavior: %s", surface, state)
				}
			}
			if found.Chats[0].Working {
				t.Fatal("find published an admission claim as Working")
			}
			t.Logf("No provider prompt exists; all five surfaces report Idle for %s", kind)
			c.ReleaseWork()
			c.ClearQueue()
			c.SetSwitching(false)
		})
	}
}

func TestProviderStatusProjectionRejectsChangeDuringEmission(t *testing.T) {
	a, _, chats := askTestApp(t)
	c := chats["B"]
	a.closeChatStates()
	a.chatStates.mu.Lock()
	a.chatStates.closed = false
	a.chatStates.mu.Unlock()
	defer a.closeChatStates()
	var changed atomic.Bool
	var views testCollector[ChatStatesView]
	var endPrompt func()
	a.sink = func(name string, value any) {
		if name == sessionhost.EventSession {
			info := value.(sessionhost.Info)
			if info.ID == c.ID() && changed.CompareAndSwap(false, true) {
				p := sessionhost.NewPrompt("Invented request at emission barrier", nil)
				c.StartTurn(&p)
				endPrompt = c.BeginPromptStatus()
			}
		}
		if name == sessionhost.EventChatState {
			views.Add(value.(ChatStatesView))
		}
	}
	a.sendChatStates()
	a.closeChatStates()
	if !changed.Load() {
		t.Fatal("session emission barrier not reached")
	}
	defer endPrompt()
	for _, view := range views.Snapshot() {
		for _, e := range view.Chats {
			if e.SessionID == c.ID() && e.Exec.State == execIdle {
				t.Fatal("old Idle view emitted after current prompt began")
			}
		}
	}
	a.chatStates.mu.Lock()
	a.chatStates.closed = false
	a.chatStates.mu.Unlock()
	a.sendChatStates()
	a.closeChatStates()
	latest := views.Snapshot()
	if len(latest) == 0 {
		t.Fatal("fresh prompt projection not published")
	}
	for _, e := range latest[len(latest)-1].Chats {
		if e.SessionID == c.ID() && e.Exec.State != execWorking {
			t.Fatal("fresh publication lost prompt status")
		}
	}
}

func TestProviderStatusProjectionCachedStateCrossesPromptAndAttachment(t *testing.T) {
	a, _, chats := askTestApp(t)
	c := chats["B"]
	old, _ := a.computeChatStates()
	computed, publish := make(chan struct{}), make(chan struct{})
	result := make(chan sessionhost.Info, 1)
	go func() {
		close(computed)
		<-publish
		// This is the same recording/publication path used by a status pass.
		a.recordChatStates(old)
		sessionhost.EmitSession(func(_ string, value any) { result <- value.(sessionhost.Info) }, c)
	}()
	<-computed
	release := c.WriteNativeAttachment()
	c.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: "codex", NativeID: "invented-new-native", ProviderSessionID: "invented-target", Generation: 2})
	release()
	p := sessionhost.NewPrompt("Invented current target request", nil)
	c.StartTurn(&p)
	endPrompt := c.BeginPromptStatus()
	defer endPrompt()
	close(publish)
	info := <-result
	if !info.Working || info.State == nil || info.State.Exec == nil || info.State.Exec.State != execWorking {
		t.Fatalf("cached-state contradiction changed: working=%v state=%+v", info.Working, info.State)
	}
	if c.NativeID() != "invented-new-native" || c.ProviderSessionID() != "invented-target" || info.StateGen == "" || info.StateVer == 0 {
		t.Fatal("target identity or publication stamp missing")
	}
	if a.chatStatesCurrent(old) {
		t.Fatal("retained view passed publication validation after attachment change")
	}
	t.Logf("Current target prompt Working=%v, published execution=%s; retained projection rejected", info.Working, info.State.Exec.State)
	c.NextTurn(nil, nil, false)
}
