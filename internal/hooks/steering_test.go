package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/bus"
)

func TestDevinCommandHooksDeliverSteeringOnce(t *testing.T) {
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ctx := context.Background()
	chat, err := b.RegisterSession(ctx, "window-devin", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	run := func(event, prompt string) string {
		t.Helper()
		input, _ := json.Marshal(map[string]string{"session_id": "agent", "prompt_id": "prompt-1", "hook_event_name": event, "prompt": prompt})
		var out bytes.Buffer
		if err := Steering(ctx, b, bytes.NewReader(input), &out); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out.String())
	}
	run("UserPromptSubmit", "Work.\n"+bus.SteerMarker(chat.ID))
	if id, _ := b.SessionOfAgent(ctx, "devin:agent"); id != chat.ID {
		t.Fatal("Devin hook did not bind the chat")
	}
	if id, _ := b.SessionOfAgent(ctx, "agent"); id != "" {
		t.Fatal("Devin collided with a Claude hook session")
	}
	b.QueueSteer(ctx, chat.ID, "Keep the existing API.")
	out := run("PostToolUse", "")
	if !strings.Contains(out, "additionalContext") || !strings.Contains(out, "Keep the existing API.") {
		t.Fatalf("PostToolUse: %s", out)
	}
	if out := run("PostToolUse", ""); out != "{}" {
		t.Fatalf("delivered twice: %s", out)
	}
	b.QueueSteer(ctx, chat.ID, "Also update the design.")
	var stop map[string]string
	if err := json.Unmarshal([]byte(run("Stop", "")), &stop); err != nil || stop["decision"] != "block" || !strings.Contains(stop["reason"], "Also update the design.") {
		t.Fatalf("Stop: %+v %v", stop, err)
	}
}

func TestAntigravityCommandHooksDeliverSteeringOnceAndRefuseSubagents(t *testing.T) {
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ctx := context.Background()
	chat, err := b.RegisterSession(ctx, "window-antigravity", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.BeginHookTurn(ctx, chat.ID, "turn-1"); err != nil {
		t.Fatal(err)
	}
	// Only the hook input fields Antigravity documents are sent.
	run := func(convID, event, lastUserInput string) string {
		t.Helper()
		input, _ := json.Marshal(map[string]string{
			"conversationId": convID,
			"hookEventName":  event,
			"lastUserInput":  lastUserInput,
		})
		var out bytes.Buffer
		if err := Steering(ctx, b, bytes.NewReader(input), &out); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out.String())
	}
	prompt1 := "Work.\n" + bus.SteerTurnMarker(chat.ID, "turn-1")
	if out := run("conv-1", "PreInvocation", prompt1); out != "{}" {
		t.Fatalf("initial PreInvocation with no steers: %s", out)
	}
	if id, _ := b.SessionOfAgent(ctx, "antigravity:conv-1"); id != chat.ID {
		t.Fatalf("Antigravity hook did not bind the chat: %q", id)
	}
	if id, _ := b.SessionOfAgent(ctx, "conv-1"); id != "" {
		t.Fatalf("Antigravity collided with an unprefixed hook session: %q", id)
	}
	key1, err := b.QueueSteer(ctx, chat.ID, "Keep the existing API.")
	if err != nil {
		t.Fatal(err)
	}
	// Another conversation in the same turn, such as a subagent's, takes
	// nothing even when its input repeats the turn's marker.
	if out := run("child-1", "PreInvocation", prompt1); out != "{}" {
		t.Fatalf("subagent PreInvocation took parent steer: %s", out)
	}
	if delivered, _ := b.SteerDelivered(ctx, key1); delivered {
		t.Fatal("subagent marked parent steer delivered")
	}
	// A delayed call from an older turn token must take nothing.
	prompt0 := "Old.\n" + bus.SteerTurnMarker(chat.ID, "turn-0")
	if out := run("conv-1", "PreInvocation", prompt0); out != "{}" {
		t.Fatalf("stale turn token took active steer: %s", out)
	}
	out := run("conv-1", "PreInvocation", prompt1)
	var pre struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal([]byte(out), &pre); err != nil || len(pre.InjectSteps) != 1 || !strings.Contains(pre.InjectSteps[0].SystemMessage.SystemMessage, "Keep the existing API.") {
		t.Fatalf("PreInvocation: %s %v", out, err)
	}
	if delivered, _ := b.SteerDelivered(ctx, key1); !delivered {
		t.Fatal("PreInvocation did not mark steer delivered")
	}
	if out := run("conv-1", "PreInvocation", prompt1); out != "{}" {
		t.Fatalf("delivered twice: %s", out)
	}
	if _, err := b.QueueSteer(ctx, chat.ID, "Also update the design."); err != nil {
		t.Fatal(err)
	}
	var stop map[string]string
	if err := json.Unmarshal([]byte(run("conv-1", "Stop", prompt1)), &stop); err != nil || stop["decision"] != "continue" || !strings.Contains(stop["reason"], "Also update the design.") {
		t.Fatalf("Stop: %+v %v", stop, err)
	}
}
