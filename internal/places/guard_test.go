package places

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"studio/internal/profile"
)

// guarded makes a test root and activates the guard with it, with the person's
// folders redirected into it as a test must do.
func guarded(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(testRootVar(), root)
	t.Setenv(profile.Current().EnvPrefix+reportFileSuffix, "")
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("USERPROFILE", filepath.Join(root, "home"))
	return root
}

func TestTheGuardAllowsAFolderInsideTheRootAndRefusesOneOutside(t *testing.T) {
	root := guarded(t)
	home, err := UserHome()
	if err != nil || home != filepath.Join(root, "home") {
		t.Fatalf("a home inside the root: %q, %v", home, err)
	}
	t.Setenv("HOME", filepath.Dir(root))
	t.Setenv("USERPROFILE", filepath.Dir(root))
	got, err := UserHome()
	if !errors.Is(err, ErrOutsideTestRoot) || got != "" {
		t.Fatalf("a home outside the root: %q, %v", got, err)
	}
	if _, err := StateHome(profile.Current()); !errors.Is(err, ErrOutsideTestRoot) {
		t.Fatalf("the state folder under a home outside the root: %v", err)
	}
	t.Setenv(profile.Current().HomeVar(), filepath.Join(root, "state"))
	if state, err := StateHome(profile.Current()); err != nil || state != filepath.Join(root, "state") {
		t.Fatalf("the state variable inside the root: %q, %v", state, err)
	}
}

// redirected turns redirect mode on for a test, with the strict variable, the
// report file and the product's home variable unset and the person's real
// folders in the environment. An outer test run that sets the home variable
// would otherwise decide where the state folder is.
func redirectedTest(t *testing.T) {
	t.Helper()
	t.Setenv(testRootVar(), "")
	t.Setenv(profile.Current().EnvPrefix+reportFileSuffix, "")
	t.Setenv(profile.Current().HomeVar(), "")
	was := guardedUnderTest
	guardedUnderTest = true
	t.Cleanup(func() { guardedUnderTest = was })
}

func TestTheGuardRedirectsWithoutTheVariable(t *testing.T) {
	redirectedTest(t)
	home, err := UserHome()
	if err != nil || !within(processRoot(), home) || home == processRoot() {
		t.Fatalf("a redirected home: %q, %v", home, err)
	}
	if cfg, err := UserConfig(); err != nil || !within(processRoot(), cfg) {
		t.Fatalf("a redirected configuration folder: %q, %v", cfg, err)
	}
	if state, err := StateHome(profile.Current()); err != nil || !within(processRoot(), state) {
		t.Fatalf("a redirected state folder: %q, %v", state, err)
	}
	t.Setenv("APPDATA", filepath.Dir(os.TempDir()))
	if got := AppData(); got == "" || !within(processRoot(), got) {
		t.Fatalf("a redirected APPDATA: %q", got)
	}
	t.Setenv("APPDATA", "")
	if got := AppData(); got != "" {
		t.Fatalf("an unset APPDATA: %q", got)
	}
	own := t.TempDir()
	t.Setenv(profile.Current().HomeVar(), own)
	if state, err := StateHome(profile.Current()); err != nil || state != own {
		t.Fatalf("a state folder a test sets inside the temporary folder: %q, %v", state, err)
	}
	if err := AccountState("the user's Path"); !errors.Is(err, ErrNotRedirectable) {
		t.Fatalf("the account under the redirect: %v", err)
	}
	if runtime.GOOS == "windows" {
		if _, err := StartMenuPrograms(); !errors.Is(err, ErrNotRedirectable) {
			t.Fatalf("a known folder under the redirect: %v", err)
		}
	}
}

func TestTheRedirectKeepsOnlySearchPathEntriesInTheTemporaryFolder(t *testing.T) {
	redirectedTest(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+filepath.Dir(os.TempDir()))
	if got := SearchPath(); got != bin {
		t.Fatalf("the search path under the redirect is %q", got)
	}
}

func TestTheRedirectIsOffWhileGuardedUnderTestIsFalse(t *testing.T) {
	t.Setenv(testRootVar(), "")
	was := guardedUnderTest
	guardedUnderTest = false
	defer func() { guardedUnderTest = was }()
	if _, active := TestRoot(); active {
		t.Fatal("the guard is on without the variable, while guardedUnderTest is false")
	}
}

func TestTheSweepRemovesOnlyOldRootsOfItsOwnNameThatAreFolders(t *testing.T) {
	dir := t.TempDir()
	mk := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Join(p, "inside"), 0o700); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-age)
		os.Chtimes(p, old, old)
		return p
	}
	oldRoot := mk("dinah-test-root-old", 48*time.Hour)
	newRoot := mk("dinah-test-root-new", time.Hour)
	other := mk("someone-elses-old", 48*time.Hour)
	target := mk("target", 48*time.Hour)
	link := filepath.Join(dir, "dinah-test-root-link")
	linked := os.Symlink(target, link) == nil
	sweepOldRoots(dir, "dinah-test-root-", time.Now().Add(-sweepAge))
	exists := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	if exists(oldRoot) || !exists(newRoot) || !exists(other) {
		t.Fatalf("old %v, new %v, other %v", exists(oldRoot), exists(newRoot), exists(other))
	}
	if linked && (!exists(link) || !exists(filepath.Join(target, "inside"))) {
		t.Fatal("the sweep followed or removed a link")
	}
}

func TestAnEnvironmentReadOutsideTheRootPanicsUnderTestAndInsideItIsReturned(t *testing.T) {
	root := guarded(t)
	t.Setenv("APPDATA", filepath.Join(root, "appdata"))
	if got := AppData(); got != filepath.Join(root, "appdata") {
		t.Fatalf("APPDATA inside the root: %q", got)
	}
	t.Setenv("APPDATA", "")
	if got := AppData(); got != "" {
		t.Fatalf("an unset variable: %q", got)
	}
	t.Setenv("APPDATA", filepath.Dir(root))
	func() {
		defer func() {
			if r := recover(); r == nil || !strings.Contains(r.(string), "outside") {
				t.Fatalf("expected a panic that says the folder is outside the root, got %v", r)
			}
		}()
		AppData()
	}()
}

func TestAWindowsKnownFolderIsRefusedBecauseNothingRedirectsIt(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("known folders are Windows's")
	}
	guarded(t)
	if _, err := StartMenuPrograms(); !errors.Is(err, ErrNotRedirectable) {
		t.Fatalf("the Start menu folder: %v", err)
	}
	// The same folder asked for with the creating form is refused the same way, before anything is made.
	if _, err := StartMenuProgramsCreating(); !errors.Is(err, ErrNotRedirectable) {
		t.Fatalf("the Start menu folder, asked for with creation: %v", err)
	}
	t.Setenv(ProgramFolderVar(profile.Current()), "")
	if _, err := ProgramFolder(profile.Current()); !errors.Is(err, ErrNotRedirectable) {
		t.Fatalf("the program folder without its variable: %v", err)
	}
	root, _ := TestRoot()
	t.Setenv(ProgramFolderVar(profile.Current()), filepath.Join(root, "programs"))
	if got, err := ProgramFolder(profile.Current()); err != nil || got != filepath.Join(root, "programs") {
		t.Fatalf("the program folder with its variable inside the root: %q, %v", got, err)
	}
}

func TestTheRootIsComparedWithoutRegardToCaseOnWindowsAndWithItElsewhere(t *testing.T) {
	root := t.TempDir()
	other := strings.ToUpper(root)
	if got := within(root, filepath.Join(other, "x")); got != (runtime.GOOS == "windows") {
		t.Fatalf("a path in another case inside the root: %v", got)
	}
	if within(root, filepath.Join(root, "..", "x")) {
		t.Fatal("a path that leaves the root by .. is inside it")
	}
	if within(root, "relative") {
		t.Fatal("a relative path is inside the root")
	}
	if !within(root, root) {
		t.Fatal("the root is not inside itself")
	}
}

func TestTheSearchPathAndLookPathSeeOnlyTheRoot(t *testing.T) {
	root := guarded(t)
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	name, file := "agentprog", "agentprog"
	if runtime.GOOS == "windows" {
		file += ".cmd"
	}
	if err := os.WriteFile(filepath.Join(bin, file), []byte("@echo off\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+filepath.Dir(root))
	if got := SearchPath(); got != bin {
		t.Fatalf("the search path under the guard is %q", got)
	}
	if got, err := LookPath(name); err != nil || got != filepath.Join(bin, file) {
		t.Fatalf("LookPath inside the root: %q, %v", got, err)
	}
	t.Setenv("PATH", filepath.Dir(root))
	var notFound *exec.Error
	if _, err := LookPath(name); !errors.As(err, &notFound) {
		t.Fatalf("LookPath of a program outside the root: %v", err)
	}
}

func TestTheAccountIsOutOfReachUnderTheGuard(t *testing.T) {
	t.Setenv(testRootVar(), "")
	was := guardedUnderTest
	guardedUnderTest = false
	defer func() { guardedUnderTest = was }()
	if err := AccountState("the user's Path"); err != nil {
		t.Fatal(err)
	}
	guarded(t)
	if err := AccountState("the user's Path"); !errors.Is(err, ErrNotRedirectable) {
		t.Fatal(err)
	}
}

func TestAReportFileCountsWhatTheGuardWouldRefuseAndLetsItThrough(t *testing.T) {
	root := guarded(t)
	report := filepath.Join(root, "report.tsv")
	t.Setenv(profile.Current().EnvPrefix+reportFileSuffix, report)
	t.Setenv("HOME", filepath.Dir(root))
	t.Setenv("USERPROFILE", filepath.Dir(root))
	got, err := UserHome()
	if err != nil || got != filepath.Dir(root) {
		t.Fatalf("a report-mode home: %q, %v", got, err)
	}
	data, err := os.ReadFile(report)
	if err != nil || !strings.Contains(string(data), "TestAReportFileCountsWhatTheGuardWouldRefuseAndLetsItThrough\tfolder\t") {
		t.Fatalf("the report has no line for this test: %q, %v", data, err)
	}
}
