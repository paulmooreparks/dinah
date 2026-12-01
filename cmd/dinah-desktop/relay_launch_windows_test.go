package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"studio/internal/acp"
	"studio/internal/helpercompat"
)

func TestGUIRelaySupportsNodePipedStdio(t *testing.T) {
	testRelayAppletExchange(t, true)
}

func TestLegacyTerminalMCPDoesNotNeedTheRelay(t *testing.T) {
	root := t.TempDir()
	program := filepath.Join(root, "dinah.exe")
	if out, err := exec.Command("go", "build", "-o", program, "studio/cmd/dinah").CombinedOutput(); err != nil {
		t.Fatalf("building command: %v\n%s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, program, "mcp")
	command.Dir = root
	command.Env = append(os.Environ(), product.HomeVar()+"="+root, helpercompat.EndpointEnv()+"=", relayEndpointVar+"=", relayTokenVar+"=")
	for _, name := range product.HostedVars() {
		command.Env = append(command.Env, name+"=")
	}
	acp.HideWindow(command)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "legacy-terminal-test"}, nil).Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tools.Tools {
		if tool.Name == "whoami" {
			found = true
		}
	}
	if !found {
		t.Fatal("legacy command did not serve its bus MCP tools")
	}
	if _, err := os.Stat(filepath.Join(root, "bus.db")); err != nil {
		t.Fatal("legacy command did not open its isolated bus", err)
	}
	if _, err := os.Stat(filepath.Join(root, relayDescriptorName)); !os.IsNotExist(err) {
		t.Fatal("legacy command unexpectedly needed a relay descriptor", err)
	}
}
