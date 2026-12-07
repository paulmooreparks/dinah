package places

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"studio/internal/profile"
)

// The guard keeps a test, or a program started for a test, away from the
// person's own folders. It has two modes.
//
// Strict mode is active in a process when the product's test root variable
// (DINAH_TEST_ROOT for Dinah) names a folder, in a built program as well as
// under go test. A folder outside the root is refused with an error that
// matches ErrOutsideTestRoot, and a folder that no environment variable can
// redirect, such as a Windows known folder, with one that matches
// ErrNotRedirectable. The gate (scripts/go-gate.ps1 -Guard on) runs this mode,
// and so does CI.
//
// Redirect mode is active only under go test, when guardedUnderTest is true
// and the variable is not set. The person's home, configuration, application
// data and state folders are answered with folders in a root that this process
// makes under the temporary folder (a name that starts with the product's name
// and ends in -test-root-, made with 0700, and swept after 24 hours), and a
// folder a test sets for itself is accepted when it is inside the temporary
// folder. The search path keeps only the entries inside the temporary folder,
// so that a program lookup finds nothing but a stand-in that a test puts
// there; the account's registry search path is not read at all. A Windows
// known folder, the account and the program folder that Windows chooses stay
// refused, and ProgramFiles stays unguarded. A built program never redirects:
// without the variable it is not guarded.
//
// A function that can return only a string cannot refuse. Under go test it
// panics, so the stack names the test. In a program that is not a test it
// logs once and returns "", so that a variable left set never crashes a
// shipped window. Every caller joins that string to a base only when it is
// not empty.

// ErrOutsideTestRoot is what errors.Is finds in the refusal of a folder
// outside the test root.
var ErrOutsideTestRoot = errors.New("a folder outside the test root")

// ErrNotRedirectable is what errors.Is finds in the refusal of a location that
// no environment variable can redirect, such as a Windows known folder or the
// account's registry, while the guard is active.
var ErrNotRedirectable = errors.New("a location that cannot be redirected into the test root")

// guardedUnderTest is whether go test redirects without the variable. It is
// false until the tests are proved to run inside the redirect.
var guardedUnderTest = false

const (
	testRootSuffix   = "TEST_ROOT"
	reportFileSuffix = "TEST_GUARD_REPORT"
)

func testRootVar() string { return profile.Current().EnvPrefix + testRootSuffix }

// TestRoot is the folder the guard keeps this process in, and whether it is
// active. A program that is started with the variable prints it in its log.
func TestRoot() (string, bool) {
	if v := strings.TrimSpace(os.Getenv(testRootVar())); v != "" {
		return canonical(v), true
	}
	if redirecting() {
		return canonical(os.TempDir()), true
	}
	return "", false
}

// redirecting is whether redirect mode is active.
func redirecting() bool {
	return testing.Testing() && guardedUnderTest && strings.TrimSpace(os.Getenv(testRootVar())) == ""
}

// redirected is the folder called name in this process's own root when redirect
// mode is active.
func redirected(name string) (string, bool) {
	if !redirecting() {
		return "", false
	}
	return filepath.Join(processRoot(), name), true
}

var (
	processRootOnce sync.Once
	processRootPath string
)

const sweepAge = 24 * time.Hour

// processRootPrefix is the start of the name of every root made for a test
// process.
func processRootPrefix() string {
	return strings.ToLower(strings.TrimRight(profile.Current().EnvPrefix, "_")) + "-test-root-"
}

// processRoot makes, once, this process's root under the temporary folder, and
// first removes the roots of earlier processes that are more than a day old.
func processRoot() string {
	processRootOnce.Do(func() {
		temp := os.TempDir()
		sweepOldRoots(temp, processRootPrefix(), time.Now().Add(-sweepAge))
		dir, err := os.MkdirTemp(temp, processRootPrefix())
		if err != nil {
			panic("places: the test root cannot be made: " + err.Error())
		}
		processRootPath = canonical(dir)
	})
	return processRootPath
}

// sweepOldRoots removes the folders in dir that start with prefix and have not
// been changed since before. It removes only a folder that is a folder itself:
// a link, a junction or a file with such a name is left alone, and what is
// removed is removed without following links.
func sweepOldRoots(dir, prefix string, before time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), prefix) || e.Type() != fs.ModeDir {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.ModTime().Before(before) {
			continue
		}
		os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// refusal is the error of a guarded folder.
type refusal struct {
	kind         error
	path, root   string
	function, at string
}

func (e *refusal) Error() string {
	return fmt.Sprintf("%s is %v %s, asked by %s", e.path, e.kind, e.root, e.function)
}
func (e *refusal) Is(target error) bool { return target == e.kind }

// place is the one function every resolution ends in. Under the guard it
// returns the path only when it is inside the root.
func place(path string, err error) (string, error) {
	if err != nil || path == "" {
		return path, err
	}
	root, active := TestRoot()
	if !active || within(root, path) {
		return path, nil
	}
	if report("folder", path) {
		return path, nil
	}
	return "", &refusal{kind: ErrOutsideTestRoot, path: path, root: root, function: callerName()}
}

// placeOrRedirect is place for a folder that the environment sets. Under the
// redirect the folder is kept when a test has set it inside the temporary
// folder, and otherwise it is the folder called name in the process's own
// root.
func placeOrRedirect(name string, ask func() (string, error)) (string, error) {
	if !redirecting() {
		return place(ask())
	}
	if path, err := ask(); err == nil && path != "" && within(canonical(os.TempDir()), path) {
		return path, nil
	}
	dir, _ := redirected(name)
	return dir, nil
}

// placeFixed asks for a location that the documented interfaces do not let a
// variable redirect, such as a Windows known folder. While the guard is active
// it is refused without asking, since the answer would be the person's own
// folder or an error; no behaviour of the interface that the documentation
// does not give is relied on.
func placeFixed(name string, ask func() (string, error)) (string, error) {
	root, active := TestRoot()
	if !active {
		return ask()
	}
	if report("fixed location", name) {
		return ask()
	}
	return "", &refusal{kind: ErrNotRedirectable, path: name, root: root, function: callerName()}
}

// placeString is place for a function that returns only a string. Under the
// redirect a folder outside the temporary folder is answered with the folder
// called redirect in the process's own root.
func placeString(path, redirect string) string {
	root, active := TestRoot()
	if !active || path == "" || within(root, path) {
		return path
	}
	if dir, ok := redirected(redirect); ok {
		return dir
	}
	if report("environment", path) {
		return path
	}
	text := (&refusal{kind: ErrOutsideTestRoot, path: path, root: root, function: callerName()}).Error()
	if testing.Testing() {
		panic("places: " + text)
	}
	loggedOnce.Do(func() { log.Printf("places: %s; it is returned empty (the test root variable is set)", text) })
	return ""
}

var loggedOnce sync.Once

// AccountState is nil when a program may read or change the person's own
// account settings, such as the registry's user environment. While the guard
// is active it returns an error that matches ErrNotRedirectable, since no
// variable puts the account inside the test root.
func AccountState(what string) error {
	root, active := TestRoot()
	if !active {
		return nil
	}
	if report("account", what) {
		return nil
	}
	return &refusal{kind: ErrNotRedirectable, path: what, root: root, function: callerName()}
}

// SearchPath is the process's search path for programs (PATH). While the guard
// is active it has only the entries inside the root.
func SearchPath() string {
	path := os.Getenv("PATH")
	root, active := TestRoot()
	if !active {
		return path
	}
	var kept []string
	for _, dir := range filepath.SplitList(path) {
		if dir != "" && within(root, dir) {
			kept = append(kept, dir)
		} else if dir != "" && !redirecting() {
			report("search path", dir)
		}
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// within reports whether path is root or below it, with symbolic links
// resolved, Windows short names expanded, and the case of Windows names
// ignored. A path that is not absolute is not inside.
func within(root, path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	a, b := canonical(root), canonical(path)
	if runtime.GOOS == "windows" {
		a, b = strings.ToLower(a), strings.ToLower(b)
	}
	rel, err := filepath.Rel(a, b)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// canonical is p made absolute, with the part of it that exists resolved: Windows
// short names are expanded and symbolic links are followed. The rest, which
// does not exist yet, is kept as it is.
func canonical(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	existing, rest := abs, ""
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return abs
		}
		rest = filepath.Join(filepath.Base(existing), rest)
		existing = parent
	}
	existing = longPath(existing)
	if resolved, err := filepath.EvalSymlinks(existing); err == nil {
		existing = resolved
	}
	if rest == "" {
		return existing
	}
	return filepath.Join(existing, rest)
}

// report records a folder that the guard would refuse, when the report file
// variable is set, and returns true, so that the folder is let through. It is
// how the tests that need converting are counted.
func report(kind, path string) bool {
	file := strings.TrimSpace(os.Getenv(profile.Current().EnvPrefix + reportFileSuffix))
	if file == "" {
		return false
	}
	test, function := "", callerName()
	pcs := make([]uintptr, 48)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		f, more := frames.Next()
		name := f.Function[strings.LastIndex(f.Function, "/")+1:]
		for _, part := range strings.Split(name, ".") {
			if strings.HasPrefix(part, "Test") && strings.HasSuffix(f.File, "_test.go") {
				test = part
			}
		}
		if test != "" || !more {
			break
		}
	}
	if f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintf(f, "%s\t%s\t%s\t%s\t%s\n", test, kind, function, path, filepath.Base(os.Args[0]))
		f.Close()
	}
	return true
}

// callerName is the function outside this package that asked for the folder.
func callerName() string {
	pcs := make([]uintptr, 16)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		f, more := frames.Next()
		if !strings.Contains(f.Function, "studio/internal/places.") {
			return f.Function
		}
		if !more {
			return "unknown"
		}
	}
}
