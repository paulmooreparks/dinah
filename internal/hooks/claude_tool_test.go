package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"studio/internal/bus"
	"studio/internal/mcpserver"
)

func TestClaudeParentToolHookDoesNotWaitForHelpers(t *testing.T) {
	for _, hosted := range []bool{false, true} {
		t.Run(map[bool]string{false: "external", true: "hosted"}[hosted], func(t *testing.T) {
			t.Setenv(bus.HostedVar, map[bool]string{false: "", true: "1"}[hosted])
			ctx := context.Background()
			b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			dir := t.TempDir()
			chat, err := b.RegisterSession(ctx, "parent", dir, "Parent")
			if err != nil {
				t.Fatal(err)
			}
			if hosted {
				mcpserver.HostedHook(ctx, b, "native-parent", "UserPromptSubmit", bus.SteerMarker(chat.ID))
				if _, err := b.QueueSteer(ctx, chat.ID, "Keep the API compatible."); err != nil {
					t.Fatal(err)
				}
			} else {
				sender, err := b.RegisterSession(ctx, "sender", dir, "Sender")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := b.Send(ctx, bus.Sender{Session: &sender}, chat.ID, "Keep the API compatible.", nil, 0); err != nil {
					t.Fatal(err)
				}
			}
			session := chat.ID
			if hosted {
				session = "native-parent"
			}
			call := func(agent string) string {
				t.Helper()
				in := map[string]string{"session_id": session, "cwd": dir, "hook_event_name": "PostToolUse"}
				if agent != "" {
					in["agent_id"] = agent
				}
				raw, _ := json.Marshal(in)
				var out bytes.Buffer
				if err := Run(ctx, b, bytes.NewReader(raw), &out); err != nil {
					t.Fatal(err)
				}
				return out.String()
			}
			if out := call("helper"); strings.Contains(out, "Keep the API") {
				t.Fatal("helper consumed parent guidance")
			}
			if err := b.SubagentStarted(ctx, session, "helper"); err != nil {
				t.Fatal(err)
			}
			if out := call("helper"); strings.Contains(out, "Keep the API") {
				t.Fatal("tracked helper consumed parent guidance")
			}
			if out := call(""); !strings.Contains(out, "Keep the API compatible.") {
				t.Fatalf("parent waited for helper: %q", out)
			}
			if out := call(""); strings.Contains(out, "Keep the API") {
				t.Fatal("guidance delivered twice")
			}
			if n, err := b.SubagentsRunning(ctx, session); err != nil || n != 1 {
				t.Fatalf("delivery changed helper observation: %d, %v", n, err)
			}
		})
	}
}
