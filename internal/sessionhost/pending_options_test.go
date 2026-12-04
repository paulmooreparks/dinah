package sessionhost

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"studio/internal/acp"
)

type idleOptionsConnection struct{ *lifecycleConnection }

func (*idleOptionsConnection) ConfigOptionRequiresIdle(acp.ConfigOption) bool { return true }

func pendingFixture(t *testing.T) (*Options, *TurnIO, *Conversation, *[]string, *[]string) {
	t.Helper()
	io, c := turnFixture()
	conn := &idleOptionsConnection{&lifecycleConnection{done: make(chan struct{})}}
	var calls, failures []string
	for _, id := range []string{"model", "mode", "effort"} {
		rows := c.Options()
		rows = append(rows, acp.ConfigOption{ID: id, Name: id, Type: "select", CurrentValue: json.RawMessage(`"a"`), Options: json.RawMessage(`[{"value":"a"},{"value":"b"},{"value":"c"}]`)})
		c.UpdateOptions(rows)
	}
	o := NewOptions(OptionsHost{
		Conversation: func(string) *Conversation { return c }, Connection: func(*Conversation) Connection { return conn },
		Call: func(_ Connection, method string, in, out any) error {
			p := in.(acp.SetConfigOptionParams)
			calls = append(calls, p.ConfigID+"="+string(p.Value.(json.RawMessage)))
			rows := c.Options()
			for i := range rows {
				if rows[i].ID == p.ConfigID {
					rows[i].CurrentValue = p.Value.(json.RawMessage)
				}
			}
			out.(*acp.ConfigOptionsResult).ConfigOptions = rows
			return nil
		},
		Save: func(*Conversation, []acp.ConfigOption, map[string]json.RawMessage) error { return nil },
		Emit: func(name string, data any) {
			if name == EventOptions {
				e := data.(map[string]any)
				if _, ok := e["pending"]; !ok {
					t.Error("options event omitted pending map")
				}
				if err, ok := e["error"].(string); ok {
					failures = append(failures, err)
				}
			}
		},
	})
	io.host.Options = func() *Options { return o }
	return o, io, c, &calls, &failures
}

func choose(t *testing.T, o *Options, id, value string) {
	t.Helper()
	if _, err := o.Set("chat", id, json.RawMessage(`"`+value+`"`)); err != nil {
		t.Fatal(err)
	}
}

func TestPendingOptionsReplaceCancelAndKeepActiveValues(t *testing.T) {
	o, io, c, calls, failures := pendingFixture(t)
	choose(t, o, "model", "b")
	choose(t, o, "model", "c")
	choose(t, o, "mode", "b")
	choose(t, o, "mode", "a")
	choose(t, o, "effort", "b")
	if len(*calls) != 0 || len(*failures) != 0 {
		t.Fatalf("selection called provider or emitted failure: %v %v", *calls, *failures)
	}
	if string(c.Options()[0].CurrentValue) != `"a"` {
		t.Fatal("selection changed active model")
	}
	pending := c.PendingOptions()
	if len(pending) != 2 || string(pending["model"]) != `"c"` {
		t.Fatal(pending)
	}
	pending["model"][1] = 'x'
	if string(c.PendingOptions()["model"]) != `"c"` {
		t.Fatal("pending values alias caller memory")
	}
	io.optionBoundary(c, func() {})
	if !reflect.DeepEqual(*calls, []string{`model="c"`, `effort="b"`}) || len(c.PendingOptions()) != 0 {
		t.Fatalf("apply %v %v", *calls, c.PendingOptions())
	}
}

func TestPendingOptionsApplyAfterCompletionBeforeQueuedPrompt(t *testing.T) {
	for _, reason := range []string{"end_turn", "cancelled", "error"} {
		t.Run(reason, func(t *testing.T) {
			o, io, c, calls, failures := pendingFixture(t)
			entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			turns := 0
			io.host.Call = func(_ Connection, method string, in, out any) error {
				turns++
				if turns == 1 {
					close(entered)
					<-release
				} else if !reflect.DeepEqual(*calls, []string{`model="b"`}) {
					t.Error("queued turn preceded held settings")
				}
				out.(*acp.PromptResult).StopReason = reason
				if reason == "error" {
					return errors.New("invented turn failure")
				}
				return nil
			}
			p := NewPrompt("first", nil)
			go func() { defer close(done); io.Run(c, &p) }()
			receiveLifecycle(t, entered)
			choose(t, o, "model", "b")
			c.Enqueue(NewPrompt("second", nil))
			if len(*calls) != 0 {
				t.Fatal("configured during prompt")
			}
			close(release)
			receiveLifecycle(t, done)
			wantTurns := 1
			if reason == "end_turn" {
				wantTurns = 2
			}
			if turns != wantTurns || !reflect.DeepEqual(*calls, []string{`model="b"`}) || len(*failures) != 0 {
				t.Fatalf("turns=%d calls=%v failures=%v", turns, *calls, *failures)
			}
		})
	}
}

func TestPendingOptionsRefusalAndChangedCatalogReportOnlyAtApply(t *testing.T) {
	for _, failure := range []string{"refusal", "unconfirmed", "catalog"} {
		t.Run(failure, func(t *testing.T) {
			o, io, c, calls, failures := pendingFixture(t)
			choose(t, o, "model", "b")
			if len(*failures) != 0 {
				t.Fatal("defer emitted error")
			}
			original := o.host.Call
			o.host.Call = func(conn Connection, method string, in, out any) error {
				if failure == "refusal" {
					return errors.New("invented provider refusal")
				}
				if failure == "unconfirmed" {
					out.(*acp.ConfigOptionsResult).ConfigOptions = c.Options()
					return nil
				}
				return original(conn, method, in, out)
			}
			if failure == "catalog" {
				rows := c.Options()
				rows[0].Options = json.RawMessage(`[{"value":"a"}]`)
				c.UpdateOptions(rows)
			}
			io.optionBoundary(c, func() {})
			io.optionBoundary(c, func() {})
			if len(*failures) != 1 || len(c.PendingOptions()) != 0 || string(c.Options()[0].CurrentValue) != `"a"` {
				t.Fatalf("failures=%v pending=%v calls=%v", *failures, c.PendingOptions(), *calls)
			}
		})
	}
}

func TestPendingOptionsDoNotCrossLifetimeBoundaries(t *testing.T) {
	for _, boundary := range []string{"close", "stop", "attachment", "connection", "registry", "switch"} {
		t.Run(boundary, func(t *testing.T) {
			o, io, c, calls, _ := pendingFixture(t)
			choose(t, o, "model", "b")
			switch boundary {
			case "close":
				c.Close()
			case "stop":
				c.ProviderStopped()
			case "attachment":
				release := c.WriteNativeAttachment()
				c.ActivateNativeAttachment(NativeAttachment{NativeID: "replacement"})
				release()
			case "connection":
				o.host.Connection = func(*Conversation) Connection { return &idleOptionsConnection{&lifecycleConnection{}} }
			case "registry":
				o.host.Conversation = func(string) *Conversation {
					return NewConversation(Identity{ID: "chat"}, InitialActivity{Open: true}, false, false)
				}
			case "switch":
				c.SetSwitching(true)
			}
			io.optionBoundary(c, func() {})
			if len(*calls) != 0 || len(c.PendingOptions()) != 0 {
				t.Fatalf("stale choice applied %v %v", *calls, c.PendingOptions())
			}
		})
	}
}

func TestPendingOptionsSettingRacingStartIsDrainedBeforePrompt(t *testing.T) {
	o, io, c, calls, _ := pendingFixture(t)
	// Admission reserves work before the worker starts its prompt.
	choose(t, o, "model", "b")
	io.host.Call = func(_ Connection, _ string, _ any, out any) error {
		if !reflect.DeepEqual(*calls, []string{`model="b"`}) {
			t.Error("dispatch preceded held choice")
		}
		out.(*acp.PromptResult).StopReason = "end_turn"
		return nil
	}
	p := NewPrompt("reserved", nil)
	io.Run(c, &p)
}

func TestPendingOptionsModelRevalidatesEffortAndContinuesOtherChoices(t *testing.T) {
	o, io, c, calls, failures := pendingFixture(t)
	choose(t, o, "model", "b")
	choose(t, o, "mode", "b")
	choose(t, o, "effort", "c")
	original := o.host.Call
	o.host.Call = func(conn Connection, method string, in, out any) error {
		err := original(conn, method, in, out)
		if in.(acp.SetConfigOptionParams).ConfigID == "model" {
			rows := out.(*acp.ConfigOptionsResult).ConfigOptions
			rows[2].Options = json.RawMessage(`[{"value":"a"}]`)
		}
		return err
	}
	io.optionBoundary(c, func() {})
	if !reflect.DeepEqual(*calls, []string{`model="b"`, `mode="b"`}) || len(*failures) != 1 {
		t.Fatalf("calls=%v failures=%v", *calls, *failures)
	}
}

func TestPendingOptionsNativeWriteJoinsAttachmentDrain(t *testing.T) {
	o, _, c, _, _ := pendingFixture(t)
	c.ReleaseWork()
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	original := o.host.Call
	o.host.Call = func(conn Connection, method string, in, out any) error {
		if c.configuration.TryLock() {
			c.configuration.Unlock()
			t.Error("native write lost configuration gate")
		}
		close(entered)
		<-release
		return original(conn, method, in, out)
	}
	go func() { defer close(done); choose(t, o, "model", "b") }()
	receiveLifecycle(t, entered)
	c.SetSwitching(true)
	c.mu.Lock()
	drain := c.providerRunsDone
	c.mu.Unlock()
	if drain == nil {
		t.Fatal("native write was absent from attachment drain")
	}
	select {
	case <-drain:
		t.Fatal("drain completed during native write")
	default:
	}
	close(release)
	receiveLifecycle(t, done)
	receiveLifecycle(t, drain)
	if err := c.WaitProviderRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestInitialOptionsStaySeparateFromDeferredSetters(t *testing.T) {
	o, _, c, calls, _ := pendingFixture(t)
	c.mu.Lock()
	c.activity.open = false
	c.mu.Unlock()
	if _, err := o.Set("chat", "model", json.RawMessage(`"b"`)); err == nil {
		t.Fatal("ordinary setter admitted an unready conversation")
	}
	if len(*calls) != 0 || len(c.PendingOptions()) != 0 {
		t.Fatal("ordinary setter dispatched or deferred before readiness")
	}
	if _, err := o.SetInitial("chat", "model", json.RawMessage(`"b"`)); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || len(c.PendingOptions()) != 0 {
		t.Fatal("initial configuration did not dispatch immediately")
	}
	c.mu.Lock()
	c.turns.promptActive = true
	c.mu.Unlock()
	if _, err := o.SetInitial("chat", "model", json.RawMessage(`"c"`)); !errors.Is(err, ErrOptionBusy) {
		t.Fatalf("initial configuration during a prompt: %v", err)
	}
	if len(*calls) != 1 {
		t.Fatal("initial configuration dispatched during a prompt")
	}
	c.mu.Lock()
	c.turns.promptActive = false
	c.activity.open = true
	c.mu.Unlock()
	if _, err := o.SetInitial("chat", "model", json.RawMessage(`"c"`)); !errors.Is(err, ErrOptionBusy) {
		t.Fatalf("initial configuration admitted after readiness: %v", err)
	}
}
