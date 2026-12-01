package main

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// The relay exists to cost less memory than the program it replaces, and a
// package it links can cost more than the relay should in total: the pipe
// library the window listens with imports the cryptographic random package, and
// a program that imports that package has about 32 MB more private memory than
// one that does not (12 MB against 44 MB, measured on Windows with this
// toolchain). So the relay's imports are held to what it needs.
func TestTheRelayImportsNothingThatCostsItsMemory(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "studio/cmd/dinah-mcp-relay").Output()
	if err != nil {
		t.Fatalf("listing the relay's imports: %v", err)
	}
	for _, path := range strings.Fields(string(out)) {
		switch {
		case path == "crypto" || strings.HasPrefix(path, "crypto/"):
			t.Errorf("the relay imports %s, which costs about 32 MB of private memory", path)
		case strings.HasPrefix(path, "github.com/Microsoft/go-winio"):
			t.Errorf("the relay imports %s, which imports crypto/rand", path)
		case path == "studio/internal/mcpserver" || path == "studio/internal/bus" || path == "studio/internal/mcprelayhost" || path == "studio/internal/localstream" && runtime.GOOS == "windows":
			t.Errorf("the relay imports %s, which belongs to the window", path)
		case path == "database/sql" || strings.HasPrefix(path, "net/http"):
			t.Errorf("the relay imports %s", path)
		}
	}
}
