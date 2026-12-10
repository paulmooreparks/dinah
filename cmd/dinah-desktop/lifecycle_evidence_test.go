package main

import (
	"context"
	"encoding/json"
	"errors"
	"studio/internal/acp"
	"studio/internal/bus"
	"studio/internal/sessionhost"
	"testing"
	"time"
)

// This peer holds the provider RPC open so the host's foreground boundary is observable.
type lifecycleEvidencePeer struct {
	*testProviderConnection
	entered chan struct{}
	finish  chan struct{}
	t       *testing.T
}

func (p *lifecycleEvidencePeer) Call(ctx context.Context, method string, params any, out any) error {
	if method == "session/prompt" {
		p.t.Logf("%s provider prompt received native=%s", time.Now().Format(time.RFC3339Nano), params.(acp.PromptParams).SessionID)
		close(p.entered)
		select {
		case <-p.finish:
		case <-ctx.Done():
			return ctx.Err()
		}
		p.t.Logf("%s provider prompt returning", time.Now().Format(time.RFC3339Nano))
	}
	return p.testProviderConnection.Call(ctx, method, params, out)
}

func TestLifecycleEvidenceBackgroundAcrossPrompt(t *testing.T) {
	a, c, s, me, turns := busChat(t)
	// Freeze the asynchronous aggregate sender: individual snapshots must carry
	// their own current task counts without depending on a later aggregate.
	a.closeChatStates()
	peer := &lifecycleEvidencePeer{c, make(chan struct{}), make(chan struct{}), t}
	setTestConnection(a, "codex", peer)
	defer func() {
		select {
		case <-peer.finish:
		default:
			close(peer.finish)
		}
	}()
	h := a.newAgentHandler()
	feed := func(raw string) {
		h.Notify("session/update", json.RawMessage(`{"sessionId":"`+s.NativeID()+`","update":`+raw+`}`))
	}
	feed(`{"sessionUpdate":"async_task_spawned","asyncTaskId":"lasting-task","taskType":"shell","name":"Invented task"}`)
	feed(`{"sessionUpdate":"async_task_spawned","asyncTaskId":"lasting-subagent","taskType":"subagent","name":"Invented subagent"}`)
	state := chatStateOf(a, s.ID())
	if state.Exec == nil || state.Exec.Tasks != 1 || state.Exec.Subagents != 1 || state.Exec.State != execBackground {
		t.Fatalf("background precondition: %+v", state.Exec)
	}
	obs := s.ObserveStatus()
	if _, ok := s.RecordStatus(obs, &state, nil); !ok {
		t.Fatal("failed initial projection")
	}
	check := func(stage, wantState string, wantTasks, wantSubagents int) {
		t.Helper()
		info := s.InfoVersioned()
		ground := chatStateOf(a, s.ID())
		t.Logf("%s %s logical=%s bus=%s host=%+v session=%+v", time.Now().Format(time.RFC3339Nano), stage, s.ID(), s.BusID(), ground.Exec, info.State.Exec)
		if info.State == nil || info.State.Exec == nil || info.State.Exec.State != wantState || info.State.Exec.Tasks != wantTasks || info.State.Exec.Subagents != wantSubagents {
			t.Errorf("%s: session=%+v want=%s/tasks=%d/subagents=%d", stage, info.State.Exec, wantState, wantTasks, wantSubagents)
		}
	}
	check("idle foreground with background task", execBackground, 1, 1)
	sendTo(t, a, me, "INVENTED-LIFECYCLE-TARGETED-IDLE")
	t.Logf("%s bus send committed for %s", time.Now().Format(time.RFC3339Nano), s.BusID())
	ring(t, a)
	select {
	case <-peer.entered:
	case <-time.After(testWait):
		t.Fatal("targeted dispatch failed")
	}
	check("provider outstanding", execWorking, 1, 1)
	close(peer.finish)
	waitTurn(t, turns)
	check("provider ended, task retained", execBackground, 1, 1)
	feed(`{"sessionUpdate":"async_task_state_update","asyncTaskId":"lasting-task","state":"completed"}`)
	check("task completed, subagent retained", execBackground, 0, 1)
	feed(`{"sessionUpdate":"async_task_state_update","asyncTaskId":"lasting-subagent","state":"completed"}`)
	check("subagent completed", execIdle, 0, 0)
}

func TestLifecycleEvidenceTargetedClosedWake(t *testing.T) {
	for _, visible := range []bool{false, true} {
		t.Run(map[bool]string{false: "without-window", true: "with-window"}[visible], func(t *testing.T) { testLifecycleEvidenceTargetedClosedWake(t, visible) })
	}
}

func testLifecycleEvidenceTargetedClosedWake(t *testing.T, visible bool) {
	a, c := providerTestApp(t)
	peer := &lifecycleEvidencePeer{c, make(chan struct{}), make(chan struct{}), t}
	setTestConnection(a, "codex", peer)
	defer func() {
		select {
		case <-peer.finish:
		default:
			close(peer.finish)
		}
	}()
	id, title := "codex:closed-lifecycle", "Invented closed lifecycle"
	cwd := t.TempDir()
	busID := bus.WindowSessionPrefix + "closed-lifecycle"
	a.saveBusSession(id, busID)
	r := watchConnects(a)
	originalSink := a.sink
	a.sink = func(name string, data any) {
		originalSink(name, data)
		switch name {
		case sessionhost.EventSession:
			info := data.(sessionhost.Info)
			if info.ID == id && info.State != nil {
				if info.State.Life == lifeOpen && info.State.Window != visible {
					t.Errorf("first and subsequent open session snapshots must reflect window intent: got window=%t want=%t v=%d", info.State.Window, visible, info.StateVer)
				}
				t.Logf("%s session publication id=%s v=%d life=%s window=%t exec=%+v", time.Now().Format(time.RFC3339Nano), info.ID, info.StateVer, info.State.Life, info.State.Window, info.State.Exec)
			}
		case sessionhost.EventChatState:
			view := data.(ChatStatesView)
			for _, entry := range view.Chats {
				if entry.SessionID == id {
					t.Logf("%s aggregate publication id=%s v=%d life=%s window=%t exec=%+v", time.Now().Format(time.RFC3339Nano), entry.SessionID, view.StateVer, entry.Life, entry.Window, entry.Exec)
				}
			}
		}
	}
	defer a.closeChatStates()
	if err := a.busHost().With(func(b *bus.Bus) error {
		s, err := b.RegisterSession(t.Context(), busID, cwd, title)
		if err != nil {
			return err
		}
		if err = b.EndSession(t.Context(), s.ID); err != nil {
			return err
		}
		t.Logf("%s chat closed logical=%s bus=%s", time.Now().Format(time.RFC3339Nano), id, busID)
		m, err := b.Send(t.Context(), bus.Sender{}, s.Address(), "INVENTED-CLOSED-LIFECYCLE-WAKE", nil, 0)
		if err == nil {
			t.Logf("%s bus receipt message=%d target=%s", time.Now().Format(time.RFC3339Nano), m.ID, busID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if visible {
		a.ChatWindows([]string{id})
	} else {
		a.ChatWindows(nil)
	}
	wakeRound(t, a)
	asks := r.take()
	if len(asks) != 1 || asks[0]["sessionId"] != id || asks[0]["background"] != !visible {
		t.Fatalf("wake requests: %v", asks)
	}
	t.Logf("%s host requested background connect id=%s", time.Now().Format(time.RFC3339Nano), id)
	openAsAsked(t, a, asks)
	ring(t, a)
	select {
	case <-peer.entered:
	case <-time.After(testWait):
		t.Fatal("closed recipient prompt did not reach provider")
	}
	info := a.session(id).InfoVersioned()
	if !info.Working || info.InBackground == visible || info.State.Exec.State != execWorking {
		t.Fatalf("closed chat did not become background Working: %+v", info.State)
	}
	close(peer.finish)
	waitTurn(t, r.turns)
	info = a.session(id).InfoVersioned()
	t.Logf("%s host turn ended id=%s life=%s window=%t exec=%+v", time.Now().Format(time.RFC3339Nano), id, info.State.Life, info.State.Window, info.State.Exec)
	if info.Working || info.State.Exec.State != execIdle || waiting(t, a, busID) != 0 {
		t.Fatal("closed chat did not settle once")
	}
	if len(prompts(c)) != 1 {
		t.Fatal("unexpected duplicate provider dispatch")
	}
}

func TestLifecycleEvidenceRepublishesHostOverlay(t *testing.T) {
	a, _ := providerTestApp(t)
	a.closeChatStates()
	const id = "test-persistent-host-overlay"
	s := putChat(a, id, sessionInitial{Open: true})
	noteTurnResult(id, errors.New("Invented persistent turn failure"))
	defer noteTurnResult(id, nil)
	_, first := a.computeChatStates()
	if len(first) == 0 || s.InfoVersioned().State.Exec.State != execStuck {
		t.Fatal("missing initial host failure")
	}
	s.BackgroundUpdate([]byte(`{"sessionUpdate":"async_task_spawned","asyncTaskId":"own","taskType":"turn","state":"running"}`))
	immediate := s.InfoVersioned()
	if immediate.State.Exec.State != execWorking {
		t.Fatal("local own turn not projected", immediate.State)
	}
	_, changed := a.computeChatStates()
	if len(changed) != 1 || changed[0] != s || s.InfoVersioned().State.Exec.State != execStuck {
		t.Fatal("persistent host failure did not request corrective session publication")
	}
	noteTurnResult(id, nil)
	_, changed = a.computeChatStates()
	if len(changed) != 1 || changed[0] != s || s.InfoVersioned().State.Exec.State != execWorking {
		t.Fatal("cleared host failure did not request fresh Working publication")
	}
}
