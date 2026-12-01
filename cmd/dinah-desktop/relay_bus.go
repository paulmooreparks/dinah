package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"

	"studio/internal/bus"
	"studio/internal/mcprelayhost"
	"studio/internal/mcpserver"
	"studio/internal/sessionhost"
)

// relayProgramPath is the relay program installed beside the window program,
// or "" when the product ships none or it is not there. The choice between the
// relay and the window program as a provider's helper is made when a chat's
// servers are registered, from this one file check. Once a registration names
// the relay, a missing or dead window fails the helper with an error and never
// starts the window program in its place.
func relayProgramPath() string {
	if product.RelayProgram == "" {
		return ""
	}
	executable, err := appletHelperExecutable()
	if err != nil {
		return ""
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return ""
	}
	name := product.RelayProgram
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(executable), name)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

// serveBusRelay serves one chat's bus tools over each stream admitted to its
// route. Each connection gets its own server for the chat the window registered
// the route for, on the window's own bus handle, so a relayed chat cannot act as
// another chat and no helper opens the bus database.
func (a *App) serveBusRelay(id string) mcprelayhost.Serve {
	return func(ctx context.Context, conn net.Conn) {
		b, err := a.busHost().Bus()
		if err != nil {
			conn.Close()
			return
		}
		if _, err := b.Session(ctx, id); err != nil {
			conn.Close()
			return
		}
		_ = mcpserver.NewWindow(b, id).SetHeld(heldRecipientsAt(configDir())).Serve(ctx, conn)
	}
}

// relayBusServer registers one chat's bus server as the relay program, with a
// route of its own that is revoked with the capability of the opening that asked
// for it. It reports false when the product has no relay program here, and the
// caller then registers the window program as before. A capability that is not
// the lifecycle's own, which only tests supply, never uses the relay, since
// nothing could revoke its route.
func (a *App) relayBusServer(capability sessionhost.ChannelCapability, id string) (map[string]any, bool, error) {
	owned, ok := capability.(*lifecycleChannel)
	if !ok || owned == nil || owned.channel == nil {
		return nil, false, nil
	}
	program := relayProgramPath()
	if program == "" {
		return nil, false, nil
	}
	endpoint, token, err := a.relayHostOwner().AddRoute(a.serveBusRelay(id))
	if err != nil {
		return nil, false, err
	}
	if owned.channel.conn != nil {
		owned.channel.conn.RegisterTraceSecret(token)
	}
	a.attachRelayRoute(owned.channel, token)
	return map[string]any{"name": bus.WindowServer, "command": program, "args": []string{},
		"env": []map[string]string{{"name": relayEndpointVar, "value": endpoint}, {"name": relayTokenVar, "value": token}}}, true, nil
}

// The relay program reads these (cmd/dinah-mcp-relay).
const (
	relayEndpointVar = "DINAH_MCP_RELAY_ENDPOINT"
	relayTokenVar    = "DINAH_MCP_RELAY_TOKEN"
)

// attachRelayRoute ties a route to the channel of the opening that asked for it:
// the channel's revocation, whether the opening failed or the provider was lost,
// revokes the route. A channel that is already revoked revokes the route at once.
func (a *App) attachRelayRoute(c *appletChannel, token string) {
	a.bridgeMu.Lock()
	b := a.appletBridge
	a.bridgeMu.Unlock()
	if b != nil {
		b.mu.Lock()
		if b.channels[c.token] == c {
			c.routes = append(c.routes, token)
			token = ""
		}
		b.mu.Unlock()
	}
	if token != "" {
		a.relayHostOwner().Revoke(token)
	}
}

// revokeRelayRoutes ends the routes a channel carries. Callers take them out of
// the channel under the bridge's lock and call this outside it.
func (a *App) revokeRelayRoutes(tokens []string) {
	if len(tokens) == 0 {
		return
	}
	owner := a.relayHostOwner()
	for _, token := range tokens {
		owner.Revoke(token)
	}
}
