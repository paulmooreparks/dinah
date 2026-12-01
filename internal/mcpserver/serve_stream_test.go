package mcpserver

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"studio/internal/bus"
)

// streamClient connects an MCP client to a server's end of a stream pair and
// returns its session.
func streamClient(t *testing.T, ctx context.Context, end net.Conn) *mcp.ClientSession {
	t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "stream-test"}, nil).Connect(ctx, &mcp.IOTransport{Reader: end, Writer: end}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func whoamiText(t *testing.T, ctx context.Context, session *mcp.ClientSession) string {
	t.Helper()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "whoami"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("whoami returned no content")
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("whoami returned %T", result.Content[0])
	}
	return text.Text
}

func waitServed(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return")
	}
}

// Each admitted stream is served by a server of its own, bound to the chat the
// window registered for it, so two chats' relays at once never answer as one
// another.
func TestServeAnswersEachStreamAsItsOwnChat(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	dir := t.TempDir()
	first, _ := b.RegisterSession(ctx, "s-first", dir, "First Chat")
	second, _ := b.RegisterSession(ctx, "s-second", dir, "Second Chat")
	type stream struct {
		session *mcp.ClientSession
		done    chan error
		want    string
		other   string
	}
	var streams []stream
	for _, chat := range []struct{ id, want, other string }{{first.ID, "First Chat", "Second Chat"}, {second.ID, "Second Chat", "First Chat"}} {
		serverEnd, clientEnd := net.Pipe()
		done := make(chan error, 1)
		id := chat.id
		go func() { done <- NewWindow(b, id).Serve(ctx, serverEnd) }()
		streams = append(streams, stream{session: streamClient(t, ctx, clientEnd), done: done, want: chat.want, other: chat.other})
	}
	for _, s := range streams {
		who := whoamiText(t, ctx, s.session)
		if !strings.Contains(who, `You are the chat "`+s.want+`"`) {
			t.Fatalf("a stream for %s answered %q", s.want, who)
		}
		if strings.Contains(who, `You are the chat "`+s.other+`"`) {
			t.Fatalf("a stream for %s answered as %s: %q", s.want, s.other, who)
		}
	}
	for _, s := range streams {
		if err := s.session.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Logf("closing a client session: %v", err)
		}
		waitServed(t, s.done)
	}
}

// Cancelling the window's context ends a stream's server and closes the stream,
// so a revoked or shut-down route leaves no handler behind.
func TestServeEndsAndClosesTheStreamWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	chat, _ := b.RegisterSession(ctx, "s-only", t.TempDir(), "Only Chat")
	serverEnd, clientEnd := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- NewWindow(b, chat.ID).Serve(ctx, serverEnd) }()
	session := streamClient(t, context.Background(), clientEnd)
	defer session.Close()
	if who := whoamiText(t, context.Background(), session); !strings.Contains(who, `You are the chat "Only Chat"`) {
		t.Fatalf("whoami: %q", who)
	}
	cancel()
	waitServed(t, done)
	_ = clientEnd.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := clientEnd.Read(make([]byte, 1)); err == nil {
		t.Fatal("the stream was left open after Serve returned")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("the stream was left open after Serve returned")
	}
}

// A server that serves a stream and one that serves standard input and output
// offer the same tools, so a relayed chat has what a helper's chat had.
func TestServeOffersTheSameToolsAsRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b, err := bus.OpenAt(filepath.Join(t.TempDir(), "bus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	chat, _ := b.RegisterSession(ctx, "s-tools", t.TempDir(), "Tools Chat")
	serverEnd, clientEnd := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- NewWindow(b, chat.ID).Serve(ctx, serverEnd) }()
	session := streamClient(t, ctx, clientEnd)
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range tools.Tools {
		have[tool.Name] = true
	}
	for _, name := range []string{"whoami", "sessions", "inbox", "send", "reply"} {
		if !have[name] {
			t.Fatalf("a relayed chat lacks the %s tool; it has %d tools", name, len(tools.Tools))
		}
	}
	cancel()
	waitServed(t, done)
}
