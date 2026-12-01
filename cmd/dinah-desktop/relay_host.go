package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"studio/internal/mcprelayhost"
)

// relayDescriptorName is the file in the state directory that tells a relay
// helper where the window listens and which route capability each service
// needs. Its name is fixed, so a provider registration written once keeps
// working after the window restarts; its contents change with each window.
const relayDescriptorName = "relay-host.json"

// relayDescriptor is what the thin helper reads (cmd/dinah-mcp-relay). The
// helper rejects a file with other fields, so the two must change together.
type relayDescriptor struct {
	Version  int    `json:"version"`
	Endpoint string `json:"endpoint"`
	Applets  string `json:"applets"`
	Idle     string `json:"idle"`
}

// relayOwner is the window's single relay host. It starts on first use, so a
// window that never launches a provider opens no endpoint, and it closes before
// the services its routes use are closed.
type relayOwner struct {
	mu         sync.Mutex
	stateDir   string
	prefix     string
	serve      mcprelayhost.Serve
	host       *mcprelayhost.Host
	endpoint   string
	descriptor string
	closed     bool
}

// newRelayOwner returns an owner that publishes its descriptor in stateDir,
// listens on an endpoint named with prefix, and serves the applet tools over the
// stream of each admitted connection. The state directory and the prefix both
// come from the running product, so two products on one machine read different
// descriptors and listen on different endpoints.
func newRelayOwner(stateDir, prefix string, serveApplets mcprelayhost.Serve) *relayOwner {
	return &relayOwner{stateDir: stateDir, prefix: prefix, serve: serveApplets}
}

// Descriptor starts the host if it is not running and returns the absolute path
// of the descriptor file a helper is given with --host-file.
func (o *relayOwner) Descriptor() (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.startLocked(); err != nil {
		return "", err
	}
	return o.descriptor, nil
}

// AddRoute starts the host if it is not running and adds a route that serves
// each admitted connection with serve. It returns the endpoint and the route's
// capability, which a helper is given in its environment. Each route is revoked
// on its own, so one chat's route ending never closes another's.
func (o *relayOwner) AddRoute(serve mcprelayhost.Serve) (endpoint, token string, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.startLocked(); err != nil {
		return "", "", err
	}
	token, err = o.host.Add(serve)
	if err != nil {
		return "", "", err
	}
	return o.endpoint, token, nil
}

// Revoke ends a route: it closes the connections admitted through it and
// refuses its capability from then on. A capability the host does not know, or
// a closed host, is ignored.
func (o *relayOwner) Revoke(token string) {
	o.mu.Lock()
	host := o.host
	o.mu.Unlock()
	if host != nil {
		host.Revoke(token)
	}
}

// startLocked starts the host and publishes its descriptor, once.
func (o *relayOwner) startLocked() error {
	if o.closed {
		return net.ErrClosed
	}
	if o.host != nil {
		return nil
	}
	if !filepath.IsAbs(o.stateDir) {
		return errors.New("the relay state directory must be absolute")
	}
	if err := os.MkdirAll(o.stateDir, 0o700); err != nil {
		return err
	}
	host, endpoint, err := mcprelayhost.Listen(o.prefix)
	if err != nil {
		return err
	}
	applets, err := host.Add(o.serve)
	if err != nil {
		host.Close()
		return err
	}
	data, err := json.Marshal(relayDescriptor{Version: 1, Endpoint: endpoint, Applets: applets})
	if err != nil {
		host.Close()
		return err
	}
	path := filepath.Join(o.stateDir, relayDescriptorName)
	if err := writeFileAtomic(path, data); err != nil {
		host.Close()
		return err
	}
	o.host, o.endpoint, o.descriptor = host, endpoint, path
	return nil
}

// Close stops admission, ends every relayed connection, joins their handlers
// and removes the descriptor. It is safe to call again, and a closed owner
// starts no further host.
func (o *relayOwner) Close() {
	o.mu.Lock()
	o.closed = true
	host, path := o.host, o.descriptor
	o.host, o.descriptor = nil, ""
	o.mu.Unlock()
	if host != nil {
		host.Close()
		_ = os.Remove(path)
	}
}

// writeFileAtomic replaces path with data, openable by the current user only
// (createOwnerOnly), so a helper never reads half a descriptor and no other
// user reads a route capability.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := createOwnerOnly(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// serveAppletRelay serves the applet tools over one admitted stream. It is the
// helper's own server run in the window: every call still carries the private
// context of its chat, and the call is resolved and authorized by the applet
// bridge exactly as a helper's call is, so the route grants no authority over
// any chat. Each connection has its own server, and the stream is closed when
// it returns.
func serveAppletRelay(stateDir string) mcprelayhost.Serve {
	return func(ctx context.Context, conn net.Conn) {
		defer conn.Close()
		server := appletMCPServer(func(capability string) (*appletBridgeClient, error) {
			return resolveAppletContext(stateDir, capability)
		})
		_ = server.Run(ctx, &mcp.IOTransport{Reader: conn, Writer: conn, MaxLineLength: -1})
	}
}

// relayHostOwner returns the window's relay owner, creating it on first use.
func (a *App) relayHostOwner() *relayOwner {
	a.relayMu.Lock()
	defer a.relayMu.Unlock()
	if a.relay == nil {
		state := configDir()
		a.relay = newRelayOwner(state, product.WindowProgram, serveAppletRelay(state))
	}
	return a.relay
}

// closeRelayHost ends the relay before the bus and the applet bridge it serves
// are closed.
func (a *App) closeRelayHost() {
	a.relayMu.Lock()
	owner := a.relay
	a.relayMu.Unlock()
	if owner != nil {
		owner.Close()
	}
}
