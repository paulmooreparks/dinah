package mcprelayhost

import (
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"studio/internal/localstream"
	"studio/internal/relaywire"
)

func connect(t *testing.T, address, token string) net.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := localstream.Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	if err := relaywire.Admit(c, token); err != nil {
		c.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func echo(ctx context.Context, c net.Conn) { _, _ = io.Copy(c, c) }

func TestRevocationClosesOnlyItsOwnConnections(t *testing.T) {
	h, address, err := Listen("dinah-desktop")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	first, err := h.Add(echo)
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.Add(echo)
	if err != nil {
		t.Fatal(err)
	}
	a, b := connect(t, address, first), connect(t, address, second)
	h.Revoke(first)
	_ = a.SetReadDeadline(time.Now().Add(time.Second))
	var buffer [4]byte
	if _, err := a.Read(buffer[:]); err == nil {
		t.Fatal("revoked connection remained open")
	}
	_ = b.SetDeadline(time.Now().Add(time.Second))
	if _, err := b.Write([]byte("live")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(b, buffer[:]); err != nil || string(buffer[:]) != "live" {
		t.Fatalf("other route was affected: %q, %v", buffer, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, err := localstream.Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := relaywire.Admit(c, first); err == nil {
		t.Fatal("revoked capability was accepted")
	}
}

func TestShutdownCancelsHandlersAndJoinsAdmission(t *testing.T) {
	h, address, err := Listen("dinah-desktop")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	entered, ended := make(chan struct{}), make(chan struct{})
	token, err := h.Add(func(ctx context.Context, c net.Conn) {
		close(entered)
		<-ctx.Done()
		var b [1]byte
		_, _ = c.Read(b[:])
		close(ended)
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = connect(t, address, token)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	incomplete, err := localstream.Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer incomplete.Close()
	if _, err := io.WriteString(incomplete, "dinah-relay/"); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() { h.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not join owned work")
	}
	select {
	case <-ended:
	default:
		t.Fatal("shutdown returned before handler ended")
	}
	if _, err := h.Add(echo); err == nil {
		t.Fatal("closed host admitted a route")
	}
}

func TestAdmissionCannotChooseAnotherRoute(t *testing.T) {
	h, address, err := Listen("dinah-desktop")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	called := make(chan struct{}, 1)
	if _, err := h.Add(func(context.Context, net.Conn) { called <- struct{}{} }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, err := localstream.Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := relaywire.Admit(c, strings.Repeat("A", 32)); err == nil {
		t.Fatal("unissued route was accepted")
	}
	select {
	case <-called:
		t.Fatal("unissued route reached a server")
	default:
	}
}

// A relay of another protocol version is refused by name, is served nothing,
// and the refusal leaves the route open for a relay of the right version.
func TestAnotherProtocolVersionIsRefusedByName(t *testing.T) {
	h, address, err := Listen("dinah-desktop")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	served := make(chan struct{}, 1)
	token, err := h.Add(func(ctx context.Context, c net.Conn) { served <- struct{}{}; _, _ = io.Copy(c, c) })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := localstream.Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, "dinah-relay/"+strconv.Itoa(relaywire.Version+1)+" "+token+"\n"); err != nil {
		t.Fatal(err)
	}
	line, err := relaywire.ReadLine(c)
	if err != nil || line != relaywire.Refusal(relaywire.Version+1) {
		t.Fatalf("reply %q: %v", line, err)
	}
	select {
	case <-served:
		t.Fatal("a relay of another version was served")
	case <-time.After(200 * time.Millisecond):
	}
	good := connect(t, address, token)
	defer good.Close()
	select {
	case <-served:
	case <-time.After(5 * time.Second):
		t.Fatal("a relay of the right version was not served after a refusal")
	}
}
