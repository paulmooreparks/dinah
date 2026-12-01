package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func idleServe(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	<-ctx.Done()
}

func TestRelayOwnerPublishesTheDescriptorTheHelperReads(t *testing.T) {
	state := t.TempDir()
	owner := newRelayOwner(state, "dinah-desktop", idleServe)
	defer owner.Close()
	path, err := owner.Descriptor()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(state, relayDescriptorName); path != want {
		t.Fatalf("descriptor at %s, want %s", path, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var d relayDescriptor
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&d); err != nil {
		t.Fatalf("the descriptor is not readable by the helper: %v", err)
	}
	if d.Version != 1 || d.Endpoint == "" || d.Applets == "" || d.Idle != "" {
		t.Fatalf("descriptor: %+v", d)
	}
	if again, err := owner.Descriptor(); err != nil || again != path {
		t.Fatalf("a second request started another host: %q %v", again, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("descriptor mode %v %v", info.Mode(), err)
		}
	}
	owner.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the descriptor outlived the host: %v", err)
	}
	if _, err := owner.Descriptor(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("a closed owner started a host: %v", err)
	}
	owner.Close()
}

// The real relay program, started the way a provider starts it, reaches the
// window's applet tools over the host and returns the window's own answer to a
// call whose context the window does not know.
func TestRelayProgramReachesTheAppletToolsThroughTheHost(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the relay program")
	}
	exe := filepath.Join(t.TempDir(), "dinah-mcp-relay")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.Command("go", "build", "-o", exe, "studio/cmd/dinah-mcp-relay")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the relay program: %v\n%s", err, out)
	}
	state := t.TempDir()
	owner := newRelayOwner(state, "dinah-desktop", serveAppletRelay(state))
	defer owner.Close()
	descriptor, err := owner.Descriptor()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	command := exec.Command(exe, "--host-file", descriptor, "--service", "applets")
	var stderr strings.Builder
	command.Stderr = &stderr
	session, err := mcp.NewClient(&mcp.Implementation{Name: "relay-test"}, nil).Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatalf("%v; the relay program said %q", err, stderr.String())
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range tools.Tools {
		have[tool.Name] = true
	}
	for _, name := range []string{"applet_discover", "applet_invoke", "applet_status", "applet_artifact", "applet_cancel"} {
		if !have[name] {
			t.Fatalf("the relayed applet server lacks %s; it has %d tools", name, len(tools.Tools))
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "applet_discover", Arguments: map[string]any{"context": "dinah-applet-v1:NOTACONTEXT"}})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatal("a call with an unknown context was answered as a success")
	}
	// Closing the host ends the relayed connection and the relay program with it.
	owner.Close()
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the relay program kept running after the host closed")
	}
}
