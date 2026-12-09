package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"studio/internal/bus"
	"studio/internal/mcpserver"
)

// The real path of a steer with a picture to a stand-in Claude chat whose
// agent waits on a subagent: the window's steer, the bus, the subagent's
// stop and the agent's next tool call. The agent's hook hands over the
// message with the picture's path, the picture is kept where the chat keeps
// its attachments, and the path is absolute.
func TestASteerWithAPictureReachesAClaudeChatAfterItsSubagent(t *testing.T) {
	a, _ := providerTestApp(t)
	ctx := context.Background()
	workspace := t.TempDir()
	s := newSessionState(&sessionSeed{ID: "claude:steer-picture", Provider: "claude", Cwd: workspace}, sessionInitial{Open: true, Working: true})
	a.mu.Lock()
	a.runtime.PutConversationLocked(s.ID(), s)
	a.mu.Unlock()
	const agent = "claude-agent-session"
	err := a.busHost().With(func(b *bus.Bus) error {
		chat, err := b.RegisterSession(ctx, "window-steer-picture", workspace, "")
		if err != nil {
			return err
		}
		s.JoinBus(chat.ID)
		// The agent's prompt carries the marker its first hook ties it by.
		mcpserver.HostedHook(ctx, b, agent, "UserPromptSubmit", "Find the parser.\n"+bus.SteerMarker(chat.ID))
		return b.SubagentStarted(ctx, agent, "foreground-subagent")
	})
	if err != nil {
		t.Fatal(err)
	}
	picture := []byte("\x89PNG\r\n\x1a\ninvented picture bytes")
	atts := []Attachment{{Kind: "file", Name: "parser.png", MimeType: "image/png", Data: base64.StdEncoding.EncodeToString(picture)}}
	if !a.CanSteer(s.ID(), atts) {
		t.Fatal("the window would not offer Steer for a picture to a Claude chat whose hooks are tied")
	}
	if err := a.Steer(s.ID(), "Use the parser in this picture.", nil, atts); err != nil {
		t.Fatal(err)
	}
	var handed string
	err = a.busHost().With(func(b *bus.Bus) error {
		if err := b.SubagentStopped(ctx, agent, "foreground-subagent"); err != nil {
			return err
		}
		handed = mcpserver.HostedHook(ctx, b, agent, "PostToolUse", "")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]map[string]string
	if err := json.Unmarshal([]byte(handed), &out); err != nil {
		t.Fatalf("the agent's next tool call was handed %s", handed)
	}
	text := out["hookSpecificOutput"]["additionalContext"]
	for _, want := range []string{"Use the parser in this picture.", "Read it with your file-reading tool before your next action"} {
		if !strings.Contains(text, want) {
			t.Errorf("the agent received no %q:\n%s", want, text)
		}
	}
	m := regexp.MustCompile(`(?m)^- (.+) \(picture\)$`).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("the agent received no picture path:\n%s", text)
	}
	path := m[1]
	if !filepath.IsAbs(path) || !strings.HasPrefix(path, filepath.Join(workspace, ".dinah", "attachments")) {
		t.Errorf("the picture is at %s, not with the chat's attachments", path)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, picture) {
		t.Errorf("the picture at the path is not the one attached: %v", err)
	}
}
