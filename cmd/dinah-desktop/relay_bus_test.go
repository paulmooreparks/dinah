package main

import (
	"context"
	"debug/pe"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"studio/internal/bus"
)

// installRelayBesideTheWindow builds the relay program into a folder, makes that
// folder the window program's, and returns the relay program's path.
func installRelayBesideTheWindow(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	name := product.RelayProgram
	window := filepath.Join(dir, product.WindowProgram)
	if runtime.GOOS == "windows" {
		name += ".exe"
		window += ".exe"
	}
	exe := filepath.Join(dir, name)
	args := []string{"build", "-o", exe}
	if runtime.GOOS == "windows" {
		args = append(args, "-ldflags", "-H windowsgui")
	}
	if out, err := exec.Command("go", append(args, "studio/cmd/dinah-mcp-relay")...).CombinedOutput(); err != nil {
		t.Fatalf("building the relay program: %v\n%s", err, out)
	}
	if runtime.GOOS == "windows" {
		binary, err := pe.Open(exe)
		if err != nil {
			t.Fatal(err)
		}
		defer binary.Close()
		header, ok := binary.OptionalHeader.(*pe.OptionalHeader64)
		if !ok || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
			t.Fatal("relay must use the Windows GUI subsystem")
		}
	}
	previous := appletHelperExecutable
	appletHelperExecutable = func() (string, error) { return window, nil }
	t.Cleanup(func() { appletHelperExecutable = previous })
	return exe
}

type registeredServer struct {
	Name    string              `json:"name"`
	Command string              `json:"command"`
	Args    []string            `json:"args"`
	Env     []map[string]string `json:"env"`
}

// busServerOf returns the bus server a chat's session was started with, read
// from the session/new request the provider received.
func busServerOf(t *testing.T, c *testProviderConnection, nth int) registeredServer {
	t.Helper()
	return serverNamed(t, c, bus.WindowServer, nth)
}

// serverNamed returns the nth server of that name that a session was started
// with, read from the session/new requests the provider received.
func serverNamed(t *testing.T, c *testProviderConnection, name string, nth int) registeredServer {
	t.Helper()
	seen := 0
	for _, call := range c.calls.Snapshot() {
		if call.method != "session/new" {
			continue
		}
		data, err := json.Marshal(call.params)
		if err != nil {
			t.Fatal(err)
		}
		var params struct {
			Servers []registeredServer `json:"mcpServers"`
		}
		if err := json.Unmarshal(data, &params); err != nil {
			t.Fatal(err)
		}
		for _, server := range params.Servers {
			if server.Name == name {
				if seen == nth {
					return server
				}
				seen++
			}
		}
	}
	t.Fatalf("session %d was not started with a %s server", nth, name)
	return registeredServer{}
}

func startRelayedServer(t *testing.T, ctx context.Context, server registeredServer) *mcp.ClientSession {
	t.Helper()
	command := exec.Command(server.Command, server.Args...)
	command.Env = os.Environ()
	for _, e := range server.Env {
		command.Env = append(command.Env, e["name"]+"="+e["value"])
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "bus-relay-test"}, nil).Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func whoamiOf(t *testing.T, ctx context.Context, session *mcp.ClientSession) string {
	t.Helper()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "whoami"})
	if err != nil || len(result.Content) == 0 {
		t.Fatalf("whoami: %v", err)
	}
	return result.Content[0].(*mcp.TextContent).Text
}

func waitEnded(t *testing.T, session *mcp.ClientSession, what string) {
	t.Helper()
	done := make(chan struct{})
	go func() { session.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatalf("%s did not end", what)
	}
}

// With the relay program installed beside the window program, a chat's bus
// tools are served by the window over the relay, as that chat and no other, and
// the route ends with the capability of the opening that asked for it.
func TestAChatsBusToolsAreRelayedAndEndWithTheirOpening(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the relay program")
	}
	relay := installRelayBesideTheWindow(t)
	a, c := providerTestApp(t)
	c.newIDs = []string{"codex:relay-one", "codex:relay-two"}
	if _, err := a.NewSessionAt(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.NewSessionAt(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	first, second := busServerOf(t, c, 0), busServerOf(t, c, 1)
	for _, s := range []registeredServer{first, second} {
		if s.Command != relay || len(s.Args) != 0 || len(s.Env) != 2 || s.Env[0]["name"] != relayEndpointVar || s.Env[1]["name"] != relayTokenVar {
			t.Fatalf("the bus server is not the relay: %+v", s)
		}
	}
	if first.Env[1]["value"] == second.Env[1]["value"] {
		t.Fatal("two chats share one route capability")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	one, two := startRelayedServer(t, ctx, first), startRelayedServer(t, ctx, second)
	whoOne, whoTwo := whoamiOf(t, ctx, one), whoamiOf(t, ctx, two)
	if !strings.Contains(whoOne, "You are the chat") || !strings.Contains(whoTwo, "You are the chat") || whoOne == whoTwo {
		t.Fatalf("each relayed chat should answer as itself:\n%q\n%q", whoOne, whoTwo)
	}
	// Revoking the first opening's channel ends the first route only.
	a.bridgeMu.Lock()
	bridge := a.appletBridge
	a.bridgeMu.Unlock()
	var firstChannel *appletChannel
	bridge.mu.Lock()
	for _, channel := range bridge.channels {
		for _, token := range channel.routes {
			if token == first.Env[1]["value"] {
				firstChannel = channel
			}
		}
	}
	bridge.mu.Unlock()
	if firstChannel == nil {
		bridge.mu.Lock()
		for token, channel := range bridge.channels {
			t.Logf("channel %s...: session %q routes %v", token[:4], channel.session, channel.routes)
		}
		bridge.mu.Unlock()
		t.Fatalf("the first route %s is not attached to a channel", first.Env[1]["value"][:6])
	}
	a.revokeAppletChannel(firstChannel)
	waitEnded(t, one, "the revoked chat's relay")
	if who := whoamiOf(t, ctx, two); who != whoTwo {
		t.Fatalf("revoking one chat's route disturbed another: %q", who)
	}
	// A capability that is no longer served is refused by the relay program.
	again := exec.Command(first.Command, first.Args...)
	again.Env = os.Environ()
	for _, e := range first.Env {
		again.Env = append(again.Env, e["name"]+"="+e["value"])
	}
	if out, err := again.CombinedOutput(); err == nil || !strings.Contains(string(out), "refused") {
		t.Fatalf("a revoked route was accepted: %v\n%s", err, out)
	}
}

// Without the relay program beside the window program, the chat's bus server is
// the window program as before.
func TestAChatsBusServerIsTheWindowProgramWhenNoRelayIsInstalled(t *testing.T) {
	dir := t.TempDir()
	window := filepath.Join(dir, product.WindowProgram)
	if runtime.GOOS == "windows" {
		window += ".exe"
	}
	previous := appletHelperExecutable
	appletHelperExecutable = func() (string, error) { return window, nil }
	t.Cleanup(func() { appletHelperExecutable = previous })
	a, c := providerTestApp(t)
	if _, err := a.NewSessionAt(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	server := busServerOf(t, c, 0)
	if server.Command != window || len(server.Args) == 0 || server.Args[0] != "--bus-mcp" {
		t.Fatalf("the bus server should be the window program: %+v", server)
	}
}

// A new opening that binds the session an earlier opening's channel holds
// retires that channel, and its relay route with it: the earlier helper is
// refused from then on. A provider switch commits this way, and a candidate that
// fails to open leaves the chat's own route alone, since it never binds.
func TestBindingAnOpeningRetiresTheEarlierOpeningsRoute(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the relay program")
	}
	installRelayBesideTheWindow(t)
	a, c := providerTestApp(t)
	if _, err := a.NewSessionAt(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	old := busServerOf(t, c, 0)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	relayed := startRelayedServer(t, ctx, old)
	if who := whoamiOf(t, ctx, relayed); !strings.Contains(who, "You are the chat") {
		t.Fatalf("whoami: %q", who)
	}
	// The provider hands out the same native session again, as a switch back to
	// it would, and the new opening's channel binds it.
	if _, err := a.NewSessionAt(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	waitEnded(t, relayed, "the retired opening's relay")
}

// With the relay program installed, the applet server a session starts with is
// the relay, given the window's descriptor file, and it reaches the window's
// applet tools.
func TestTheAppletServerIsTheRelayWhenItIsInstalled(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the relay program")
	}
	relay := installRelayBesideTheWindow(t)
	a, c := providerTestApp(t)
	if _, err := a.NewSessionAt(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	server := serverNamed(t, c, product.AppletServer, 0)
	descriptor := filepath.Join(configDir(), relayDescriptorName)
	if server.Command != relay || strings.Join(server.Args, " ") != "--host-file "+descriptor+" --service applets" {
		t.Fatalf("the applet server is not the relay: %+v", server)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session := startRelayedServer(t, ctx, server)
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tools.Tools {
		found = found || tool.Name == "applet_discover"
	}
	if !found {
		t.Fatalf("the relayed applet server lacks applet_discover; it has %d tools", len(tools.Tools))
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "applet_discover", Arguments: map[string]any{"context": "dinah-applet-v1:NOTACONTEXT"}})
	if err != nil || !result.IsError {
		t.Fatalf("an unknown context should be refused by the window: %v %+v", err, result)
	}
}

// Without the relay program, the applet server is the window program as before.
func TestTheAppletServerIsTheWindowProgramWhenNoRelayIsInstalled(t *testing.T) {
	dir := t.TempDir()
	window := filepath.Join(dir, product.WindowProgram)
	if runtime.GOOS == "windows" {
		window += ".exe"
	}
	previous := appletHelperExecutable
	appletHelperExecutable = func() (string, error) { return window, nil }
	t.Cleanup(func() { appletHelperExecutable = previous })
	a, c := providerTestApp(t)
	if _, err := a.NewSessionAt(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	server := serverNamed(t, c, product.AppletServer, 0)
	if server.Command != window || len(server.Args) == 0 || server.Args[0] != "--applet-mcp" {
		t.Fatalf("the applet server should be the window program: %+v", server)
	}
}
