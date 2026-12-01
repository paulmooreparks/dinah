// Package mcprelayhost owns authenticated local MCP connections in the window.
// The small helper does not import this package or its server dependencies.
package mcprelayhost

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"studio/internal/localstream"
	"studio/internal/relaywire"
)

// Serve owns one admitted MCP connection until the client leaves or ctx is
// cancelled. It must return after cancellation and connection closure.
type Serve func(ctx context.Context, connection net.Conn)

type route struct {
	ctx    context.Context
	cancel context.CancelFunc
	serve  Serve
}

type Host struct {
	mu          sync.Mutex
	listener    net.Listener
	closed      bool
	routes      map[string]*route
	connections map[net.Conn]*route
	wg          sync.WaitGroup
	done        chan struct{}
	cleanup     func()
}

// Listen creates an instance-local endpoint whose name starts with the
// product's prefix (lower-case letters, digits and hyphens), so two products on
// one machine never share a pipe name or a socket directory. Unix socket
// directories are fresh and private; no existing path is removed to make a
// listener succeed.
func Listen(prefix string) (*Host, string, error) {
	if !validPrefix(prefix) {
		return nil, "", errors.New("relay endpoint prefix must be lower-case letters, digits and hyphens")
	}
	address := `\\.\pipe\` + prefix + `-mcp-` + rand.Text()
	cleanup := func() {}
	if runtime.GOOS != "windows" {
		dir, err := os.MkdirTemp("", prefix+"-mcp-")
		if err != nil {
			return nil, "", err
		}
		address = filepath.Join(dir, "mcp.sock")
		cleanup = func() { _ = os.Remove(dir) }
	}
	l, err := localstream.Listen(address)
	if err != nil {
		cleanup()
		return nil, "", err
	}
	h := New(l)
	h.cleanup = cleanup
	return h, address, nil
}

func validPrefix(prefix string) bool {
	if prefix == "" || len(prefix) > 40 {
		return false
	}
	for _, c := range prefix {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// New owns listener, including closing it on shutdown. Admission is bounded so
// incomplete preludes cannot create unbounded handlers in the window.
func New(listener net.Listener) *Host {
	h := &Host{listener: listener, routes: map[string]*route{}, connections: map[net.Conn]*route{}, done: make(chan struct{})}
	h.wg.Add(1)
	go h.accept()
	return h
}

func (h *Host) Add(serve Serve) (string, error) {
	if serve == nil {
		return "", errors.New("relay route requires a server")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return "", net.ErrClosed
	}
	for {
		token := rand.Text()
		if h.routes[token] != nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		h.routes[token] = &route{ctx: ctx, cancel: cancel, serve: serve}
		return token, nil
	}
}

// Revoke closes both future admission and every live connection for this
// route. Handlers are joined by Close, outside the caller's session locks.
func (h *Host) Revoke(token string) {
	h.mu.Lock()
	r := h.routes[token]
	delete(h.routes, token)
	var active []net.Conn
	if r != nil {
		for c, owner := range h.connections {
			if owner == r {
				active = append(active, c)
			}
		}
	}
	h.mu.Unlock()
	if r != nil {
		r.cancel()
	}
	for _, c := range active {
		c.Close()
	}
}

func (h *Host) accept() {
	defer h.wg.Done()
	for {
		c, err := h.listener.Accept()
		if err != nil {
			return
		}
		h.mu.Lock()
		if h.closed || len(h.connections) >= 128 {
			h.mu.Unlock()
			c.Close()
			continue
		}
		h.connections[c] = nil
		h.wg.Add(1)
		h.mu.Unlock()
		go h.handle(c)
	}
}

func (h *Host) handle(c net.Conn) {
	defer h.wg.Done()
	defer c.Close()
	defer func() { h.mu.Lock(); delete(h.connections, c); h.mu.Unlock() }()
	if err := localstream.CheckPeer(c); err != nil {
		return
	}
	if c.SetDeadline(time.Now().Add(relaywire.AdmissionTimeout)) != nil {
		return
	}
	version, token, err := relaywire.Offer(c)
	if err != nil {
		return
	}
	if version != relaywire.Version {
		// A relay of another version is told which versions disagree, so the
		// person is not left with an unexplained refusal, and is served nothing.
		_, _ = io.WriteString(c, relaywire.Refusal(version)+"\n")
		return
	}
	h.mu.Lock()
	r := h.routes[token]
	if h.closed {
		r = nil
	}
	if r != nil {
		h.connections[c] = r
	}
	h.mu.Unlock()
	if r == nil {
		_, _ = io.WriteString(c, "NO\n")
		return
	}
	if _, err := io.WriteString(c, "OK\n"); err != nil {
		return
	}
	if c.SetDeadline(time.Time{}) != nil {
		return
	}
	r.serve(r.ctx, c)
}

// Close prevents admission, cancels every route and joins all owned handlers.
// Concurrent Close calls all wait for the same completed shutdown.
func (h *Host) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		<-h.done
		return
	}
	h.closed = true
	var active []net.Conn
	var routes []*route
	for c := range h.connections {
		active = append(active, c)
	}
	for _, r := range h.routes {
		routes = append(routes, r)
	}
	clear(h.routes)
	h.mu.Unlock()
	h.listener.Close()
	for _, r := range routes {
		r.cancel()
	}
	for _, c := range active {
		c.Close()
	}
	h.wg.Wait()
	if h.cleanup != nil {
		h.cleanup()
	}
	close(h.done)
}
