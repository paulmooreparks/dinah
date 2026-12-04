package sessionhost

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"studio/internal/acp"
)

type bindingCancelConnection struct {
	*lifecycleConnection
	notify func(string, any) error
}

func (c *bindingCancelConnection) Notify(method string, params any) error {
	return c.notify(method, params)
}

func TestFoundationAttachmentCancelKeepsConnectionAndNativeAddressTogether(t *testing.T) {
	runner, _ := turnFixture()
	chat := NewConversation(Identity{ID: "stable-cancel", NativeID: "native-cancel", Provider: "fixture"}, InitialActivity{Open: true}, false, false)
	assertLeased := func() {
		t.Helper()
		if chat.binding.TryLock() {
			chat.binding.Unlock()
			t.Fatal("cancel did not hold its attachment lease")
		}
	}
	called := false
	questionsCancelled := false
	conn := &bindingCancelConnection{lifecycleConnection: &lifecycleConnection{}, notify: func(method string, params any) error {
		assertLeased()
		if method != "session/cancel" || params.(acp.CancelParams).SessionID != "native-cancel" {
			t.Fatal("cancel used the wrong transport address")
		}
		called = true
		return nil
	}}
	runner.host.SessionConnection = func(*Conversation) Connection {
		assertLeased()
		if !questionsCancelled {
			t.Fatal("native cancellation preceded permission settlement")
		}
		return conn
	}
	runner.host.CancelQuestions = func(id string) {
		if id != chat.ID() {
			t.Fatal("permission cancellation lost the stable chat identity")
		}
		questionsCancelled = true
	}
	if err := runner.CancelConversation(chat); err != nil || !called {
		t.Fatal("native cancellation was not submitted", err)
	}
	if !chat.binding.TryLock() {
		t.Fatal("cancel retained the attachment lease")
	}
	chat.binding.Unlock()
}

func TestFoundationAttachmentRetainsAllocatedConnection(t *testing.T) {
	chat := NewConversation(Identity{ID: "stable-transport", Provider: "fixture"}, InitialActivity{Open: true}, false, false)
	conn := &lifecycleConnection{}
	release := chat.WriteNativeAttachment()
	chat.ActivateNativeAttachment(NativeAttachment{Provider: "fixture", NativeID: "allocated-native", ProviderSessionID: "target-session", Generation: 2, Connection: conn})
	release()
	if chat.NativeConnection() != conn {
		t.Fatal("activation lost its prepared transport")
	}
	raw, err := json.Marshal(NativeAttachment{Connection: conn})
	if err != nil || string(raw) == "" {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	json.Unmarshal(raw, &fields)
	if _, ok := fields["Connection"]; ok {
		t.Fatal("transport authority entered serialized attachment data")
	}
}

func TestFoundationSwitchPromptUsesOneGatedCapturedTurn(t *testing.T) {
	runner, chat := turnFixture()
	runner.host.RegisterProviderRun = func(*Conversation, func() bool) (bool, error) {
		t.Fatal("controlled handoff recursively entered operation admission")
		return false, nil
	}
	chat.ReleaseWork()
	chat.foundationCapture = &FoundationCapture{}
	chat.foundationGeneration = 7
	chat.SetSwitching(true)
	chat.Enqueue(NewPrompt("Queued after the handoff", nil))
	commits, dispatches := 0, 0
	runner.host.FinishTranscript = func(*Conversation, error, string) { commits++ }
	call := func(_ context.Context, _ Connection, params acp.PromptParams, out any) error {
		dispatches++
		if params.SessionID != chat.NativeID() || !chat.Switching() {
			t.Fatal("handoff lost its native address or ordinary-send gate")
		}
		out.(*acp.PromptResult).StopReason = "end_turn"
		return nil
	}
	p := NewPrompt("Bounded handoff brief", nil).WithLabel("Context")
	if called, err := runner.RunSwitchPrompt(context.Background(), chat, 6, p, call); called || err == nil {
		t.Fatal("stale generation was dispatched")
	}
	called, err := runner.RunSwitchPrompt(context.Background(), chat, 7, p, call)
	if !called || err != nil || dispatches != 1 || commits != 1 || chat.QueueCount() != 1 || chat.Working() {
		t.Fatal("handoff did not finish one captured turn while retaining the queued prompt", called, err, dispatches, commits)
	}
	if err := chat.WaitProviderRuns(context.Background()); err != nil {
		t.Fatal("handoff runner did not drain", err)
	}
}

func TestFoundationPromptRebindFailureKeepsUnsentInput(t *testing.T) {
	for _, asked := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "question"}[asked], func(t *testing.T) {
			runner, chat := turnFixture()
			failure := errors.New("invented provider preparation failure")
			calls := 0
			runner.host.RebindPrompt = func(_ *Conversation, p Prompt) (Prompt, error) { return p, failure }
			runner.host.Call = func(Connection, string, any, any) error { calls++; return nil }
			p := NewPrompt("Original unsent input", nil).WithLabel("Invented label")
			if asked {
				p = chat.WithReply(context.Background(), p)
			}
			runner.Run(chat, &p)
			if calls != 0 || chat.Working() {
				t.Fatal("failed preparation dispatched work or retained a work reservation")
			}
			queued := chat.ClearQueue()
			if asked {
				if len(queued) != 0 {
					t.Fatal("a failed question remained queued for a later send")
				}
				_, end, complete := p.Wait(context.Background())
				if !complete || !errors.Is(end.Err, failure) {
					t.Fatal("failed question did not resolve with its preparation error")
				}
			} else if len(queued) != 1 || queued[0].Text() != p.Text() || queued[0].Label() != p.Label() {
				t.Fatal("preparation failure lost or changed the unsent input")
			}
		})
	}
}

func TestFoundationProviderRunDrain(t *testing.T) {
	c := NewConversation(Identity{ID: "stable", Provider: "codex"}, InitialActivity{Open: true}, false, false)
	c.beginProviderRun()
	c.beginProviderRun()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.WaitProviderRuns(canceled); !errors.Is(err, context.Canceled) {
		t.Fatal("drain ignored cancellation", err)
	}
	c.endProviderRun()
	if err := c.WaitProviderRuns(canceled); !errors.Is(err, context.Canceled) {
		t.Fatal("one outstanding runner was lost", err)
	}
	c.endProviderRun()
	if err := c.WaitProviderRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestFoundationProviderDrainIncludesFinalCaptureCommit(t *testing.T) {
	runner, chat := turnFixture()
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	runner.host.CommitTurn = func(*Conversation, map[string]any) *LoggedEvent {
		close(entered)
		<-release
		return nil
	}
	p := NewPrompt("Invented captured turn", nil)
	go func() { defer close(finished); runner.Run(chat, &p) }()
	<-entered
	if chat.Working() {
		close(release)
		<-finished
		t.Fatal("barrier did not reach the final commit after working cleared")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := chat.WaitProviderRuns(canceled); !errors.Is(err, context.Canceled) {
		close(release)
		<-finished
		t.Fatal("runner drain finished before the capture commit", err)
	}
	close(release)
	<-finished
	if err := chat.WaitProviderRuns(context.Background()); err != nil {
		t.Fatal("completed capture did not release the runner", err)
	}
}
func TestFoundationAttachmentPreservesConversation(t *testing.T) {
	c, _, _ := foundationReplyFixture(t)
	original := c.ID()
	gate := c.BeginSubmission()
	defer gate.Release()
	release := c.WriteNativeAttachment()
	c.ActivateNativeAttachment(NativeAttachment{Provider: "claude", NativeID: "native-target", ProviderSessionID: "target-attachment", Generation: 2})
	release()
	if c.ID() != original || c.NativeID() != "native-target" || c.Provider() != "claude" || c.ProviderSessionID() != "target-attachment" {
		t.Fatal("stable conversation or native address changed incorrectly")
	}
	p := foundationReplyPrompt(c, 1024)
	if p.reply.stored.session != "target-attachment" || p.reply.stored.generation != 2 {
		t.Fatal("reply owner does not match committed attachment")
	}
	if c.TrySubmission() != nil {
		t.Fatal("attachment change replaced the existing submission gate")
	}
}
func TestFoundationHandlerAttachmentLease(t *testing.T) {
	h, _, order := handlerFixture(t)
	held, released := false, 0
	h.host.AcquireSession = func(_ Connection, id string) (string, func(), bool) {
		held = true
		return id, func() { held = false; released++; *order = append(*order, "released") }, true
	}
	original := h.host.RecordConversationUpdate
	h.host.RecordConversationUpdate = func(c *Conversation, raw json.RawMessage, keep bool) *LoggedEvent {
		if !held {
			t.Fatal("capture lost attachment lease")
		}
		return original(c, raw, keep)
	}
	notifyHandler(h, `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"invented answer"}}`)
	if held || released != 1 || (*order)[len(*order)-1] != "released" {
		t.Fatal("update attachment lease not released")
	}
	_, _ = h.Request(context.Background(), "invented/unsupported", json.RawMessage(`{"sessionId":"chat"}`))
	if held || released != 2 {
		t.Fatal("request attachment lease not released")
	}
	before := len(*order)
	h.host.AcquireSession = func(Connection, string) (string, func(), bool) { return "", nil, false }
	notifyHandler(h, `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"stale event"}}`)
	if len(*order) != before {
		t.Fatal("stale attachment reached handler effects")
	}
}
