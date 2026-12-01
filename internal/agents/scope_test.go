package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"studio/internal/acp"
)

func writeProgram(t *testing.T, dir, name string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".exe")
	if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// A scope replaces the whole search: only its folders are listed, and the
// process's search path, the account's current one and the install folders are
// never read. A scope with no folders finds nothing and does not fall back.
func TestScopeReplacesTheSearch(t *testing.T) {
	scoped, onPath, install := t.TempDir(), t.TempDir(), t.TempDir()
	inScope := writeProgram(t, scoped, "fake-agent")
	writeProgram(t, onPath, "fake-agent")
	// The install folder of Windows for Codex, redirected to a folder that
	// holds a program of that name.
	writeProgram(t, filepath.Join(install, "npm"), "codex")
	t.Setenv("PATH", onPath)
	t.Setenv("APPDATA", install)
	t.Setenv("LOCALAPPDATA", install)

	reads := 0
	saved := installedPathOf
	installedPathOf = func() string { reads++; return onPath }
	defer func() { installedPathOf = saved }()

	if got := FindExecutableScoped("fake-agent", nil, &Scope{Folders: []string{scoped}}); !sameFile(got, inScope) {
		t.Fatalf("a scoped search found %q, want the program in the scope's folder %q", got, inScope)
	}
	if reads != 0 {
		t.Fatal("a scoped search read the account's search path")
	}
	for _, name := range []string{"fake-agent", "codex"} {
		for _, folders := range [][]string{nil, {}, {"relative"}} {
			if got := FindExecutableScoped(name, nil, &Scope{Folders: folders}); got != "" {
				t.Fatalf("a scope with folders %q found %q for %s, so it fell back to the usual search", folders, got, name)
			}
		}
	}
	if reads != 0 {
		t.Fatal("an empty scope read the account's search path")
	}
	// The usual search is unchanged, and reads the account's search path.
	if got := FindExecutable("fake-agent", nil); got == "" {
		t.Fatal("the usual search found nothing on the search path")
	}
	if reads == 0 {
		t.Fatal("the usual search no longer reads the account's search path, so this test shows nothing")
	}
}

// A scope starts nothing outside its folders: Devin's check runs only on the
// devin programs in the scope, and an empty scope checks none.
func TestScopeProbesOnlyItsFolders(t *testing.T) {
	scoped, onPath := t.TempDir(), t.TempDir()
	inScope, outside := writeDevin(t, scoped), writeDevin(t, onPath)
	t.Setenv("PATH", onPath)
	savedProbe, savedRelease := probeACP, releaseOf
	defer func() { probeACP, releaseOf = savedProbe, savedRelease }()
	var started []string
	releaseOf = func(path string) string { started = append(started, path); return "" }
	probeACP = func(path string) (acp.InitializeResult, error) {
		started = append(started, path)
		return acp.InitializeResult{ProtocolVersion: ProtocolVersion, AgentInfo: &acp.Implementation{Name: "devin", Version: "1.0.0"}}, nil
	}

	if path, _ := FindDevinScoped(nil, &Scope{Folders: []string{scoped}}); !sameFile(path, inScope) {
		t.Fatalf("a scoped Devin search found %q, want %q", path, inScope)
	}
	for _, p := range started {
		if sameFile(p, outside) {
			t.Fatalf("a scoped search started a program outside its folders: %q", started)
		}
	}
	started = nil
	if path, found := FindDevinScoped(nil, &Scope{}); path != "" || len(found) != 0 || len(started) != 0 {
		t.Fatalf("an empty scope found %q and started %q", path, started)
	}
}

func TestScopeContains(t *testing.T) {
	inside, outside := t.TempDir(), t.TempDir()
	in, out := writeProgram(t, inside, "fake-agent"), writeProgram(t, outside, "fake-agent")
	scope := &Scope{Folders: []string{inside}}
	if !scope.Contains(in) || scope.Contains(out) {
		t.Fatalf("Contains(inside) = %v, Contains(outside) = %v", scope.Contains(in), scope.Contains(out))
	}
	if !(*Scope)(nil).Contains(out) {
		t.Fatal("a nil scope limits nothing, so it contains every path")
	}
	if (&Scope{}).Contains(in) {
		t.Fatal("an empty scope contains a program")
	}
}

func sameFile(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// writeDevin makes a devin.exe that passes Windows's console-program check,
// by copying a console program that ships with the system. It is never run:
// the tests replace the checks that would start it.
func writeDevin(t *testing.T, dir string) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		return writeProgram(t, dir, "devin")
	}
	to := filepath.Join(dir, "devin.exe")
	copyFile(t, filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe"), to)
	return to
}
