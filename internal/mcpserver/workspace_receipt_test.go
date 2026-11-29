package mcpserver

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"studio/internal/bus"
)

func TestWorkspaceReceiptNamesRecipientsAndClosedChats(t *testing.T) {
	ctx := context.Background()
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	dir := t.TempDir()
	for _, name := range []string{"Builder", "Pages", "Lead", "Removed"} {
		s, err := b.RegisterSession(ctx, "window-"+name, dir, name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "Lead" {
			if err = b.EndSession(ctx, s.ID); err != nil {
				t.Fatal(err)
			}
		}
		if name == "Removed" {
			if err = b.RemoveRecipient(ctx, s.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	ws, err := b.EnsureWorkspace(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := b.Send(ctx, bus.Sender{}, ws.Name, "Please release", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Taking delivery before formatting must not erase the recipient list.
	if _, _, err = b.Deliver(ctx, "window-Builder", "UserPromptSubmit"); err != nil {
		t.Fatal(err)
	}
	got := New(b).sentReceipt(ctx, sent).Content[0].(*mcp.TextContent).Text
	for _, want := range []string{"Sent to open chats: Builder, Pages.", "Closed chats did not receive it: Lead.", "Send to a chat's title to open it in the background."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "Removed") {
		t.Fatalf("removed chat advertised: %s", got)
	}
	for _, id := range []string{"window-Builder", "window-Pages"} {
		if err = b.EndSession(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	sent, err = b.Send(ctx, bus.Sender{}, ws.Name, "Wait for the workspace", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	got = New(b).sentReceipt(ctx, sent).Content[0].(*mcp.TextContent).Text
	if !strings.Contains(got, "No open chat received a copy") || !strings.Contains(got, "Closed chats did not receive it: Builder, Lead, Pages.") {
		t.Fatalf("empty workspace receipt: %s", got)
	}
	sent, err = b.Send(ctx, bus.Sender{}, "Lead", "Direct message", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	got = New(b).sentReceipt(ctx, sent).Content[0].(*mcp.TextContent).Text
	if strings.Contains(got, "open chats") || strings.Contains(got, "Closed chats") {
		t.Fatalf("direct receipt changed: %s", got)
	}
}
