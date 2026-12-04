// Package installisolation tests what the real window program's finishing step
// (--install) does to the places it must leave alone when a home or program
// folder override is set. It builds the real window program and runs it with
// its whole environment replaced, so that its default home folder and, where
// the system lets an environment variable choose it, its default program
// folder are invented sentinel trees. A sentinel tree is hashed before and
// after, and the program's own report of what it moved, installed and removed
// is read, so an operation the program made on a default place is seen
// whether or not it changed a file's bytes.
//
// What the finishing step reports is the evidence of attempted operations that
// exists today. The installer writes no record of its attempts, so an
// operation that was tried and failed without a message is not visible here.
//
// The tests describe what each scenario should leave untouched. Where the
// installer does not yet do that, the scenario names the property it breaks,
// the test requires exactly that violation and no other, and it fails when the
// defect is fixed so that the entry is removed and the property is enforced.
package installisolation

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"studio/internal/installlayout"
	"studio/internal/profile"
	"studio/internal/programs"
)

var windowExe string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "installisolation-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := func() int {
		defer os.RemoveAll(dir)
		root, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}").Output()
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot find the module folder:", err)
			return 1
		}
		windowExe = filepath.Join(dir, programs.FileName(profile.Current().WindowProgram))
		tags := "desktop,production"
		env := append(os.Environ(), "CGO_ENABLED=0")
		if runtime.GOOS != "windows" {
			tags += ",webkit2_41"
			env = append(os.Environ(), "CGO_ENABLED=1")
		}
		build := exec.Command("go", "build", "-tags", tags, "-o", windowExe, "./cmd/dinah-desktop")
		build.Dir = strings.TrimSpace(string(root))
		build.Env = env
		if out, err := build.CombinedOutput(); err != nil {
			if os.Getenv("DINAH_ISOLATION_REQUIRE_BUILD") == "1" {
				fmt.Fprintf(os.Stderr, "the window program did not build: %v\n%s\n", err, out)
				return 1
			}
			fmt.Println("SKIP: the window program cannot be built here:", err)
			windowExe = ""
		}
		return m.Run()
	}()
	os.Exit(code)
}

// observation is what a run of the finishing step left and said.
type observation struct {
	exit   int
	output string
}

func write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func digest(t *testing.T, dir string) string {
	t.Helper()
	if _, err := os.Stat(dir); err != nil {
		return "absent"
	}
	inv, err := installlayout.Take(dir)
	if err != nil {
		t.Fatal(err)
	}
	return inv.Digest()
}

// legacyBin puts an earlier layout's programs in bin: the programs, a set-aside
// copy, a notices file and a canary that is nobody's business.
func legacyBin(t *testing.T, bin, label string) {
	p := profile.Current()
	write(t, filepath.Join(bin, programs.FileName(p.CommandProgram)), label+" command line", 0o755)
	write(t, filepath.Join(bin, programs.FileName(p.WindowProgram)), label+" window", 0o755)
	write(t, filepath.Join(bin, programs.FileName(p.WindowProgram)+".old-20260101000000000"), label+" earlier window", 0o755)
	write(t, filepath.Join(bin, "THIRD-PARTY-NOTICES.md"), label+" notices", 0o644)
	write(t, filepath.Join(bin, "canary.txt"), label+" canary", 0o644)
}

// defaultBin is the earlier bin under a default home, which is the user's
// profile folder plus the product's home folder name.
func defaultBin(home string) string { return filepath.Join(home, profile.Current().HomeFolder, "bin") }

// run runs the real window program's finishing step with a replaced
// environment: the home and the data folders are the sentinels, and the
// overrides are exactly those given.
func run(t *testing.T, exe, home, data string, overrides map[string]string) observation {
	t.Helper()
	env := []string{"PATH=" + os.Getenv("PATH")}
	if runtime.GOOS == "windows" {
		// The temporary folder is outside the sentinel trees, so the harness never
		// changes the places it is watching.
		tmp := t.TempDir()
		env = append(env, "SystemRoot="+os.Getenv("SystemRoot"), "ComSpec="+os.Getenv("ComSpec"),
			"TEMP="+tmp, "TMP="+tmp,
			"USERPROFILE="+home, "APPDATA="+filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"))
	} else {
		env = append(env, "HOME="+home, "TMPDIR="+t.TempDir(), "XDG_DATA_HOME="+data)
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	cmd := exec.Command(exe, "--install")
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("the finishing step did not run: %v", err)
	}
	return observation{exit: code, output: out.String()}
}

// scenario is one combination of overrides, with what it should leave alone
// and the violations the installer is known to commit today.
type scenario struct {
	name string
	// overrides says which of the two variables are set.
	home, programsDir bool
	// seedExplicitBin puts legacy programs in the explicit home's bin.
	seedExplicitBin bool
	// platforms the scenario can be isolated on.
	needsDefaultProgramsSentinel bool
	// known violations of the desired properties, by property name.
	known map[string]string
}

const (
	propDefaultHome     = "the default home folder is untouched"
	propDefaultPrograms = "the default program folder is untouched"
	propExplicitMove    = "the explicit home's legacy programs moved into the explicit program folder"
)

func TestFinishingStepIsolation(t *testing.T) {
	if windowExe == "" {
		t.Skip("the window program could not be built here")
	}
	scenarios := []scenario{
		{
			name:        "only the program folder override set",
			programsDir: true,
			known: map[string]string{
				propDefaultHome: "the earlier bin is taken from the default home, so the person's real legacy programs are moved into the override folder",
			},
		},
		{
			name:                         "only the home override set",
			home:                         true,
			needsDefaultProgramsSentinel: true,
			// Measured on Linux in a hosted run: the default program folder is not
			// changed. The sweep that the finishing step runs there removes nothing,
			// because the set-aside service supports removal only on Windows, and
			// nothing is seeded in the explicit earlier bin to move. On Windows the
			// same case is refused before any change, and is tested separately.
		},
		{
			name:            "both overrides set, as a rehearsal sets them",
			home:            true,
			programsDir:     true,
			seedExplicitBin: true,
		},
	}
	for _, sc := range scenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			if sc.needsDefaultProgramsSentinel && runtime.GOOS == "windows" {
				t.Skip("on Windows the default program folder is a known folder, which no environment variable redirects, so it cannot be an invented sentinel here")
			}
			base := t.TempDir()
			defaultHome, data := filepath.Join(base, "default-home"), filepath.Join(base, "default-data")
			explicitHome, explicitPrograms := filepath.Join(base, "explicit-home"), filepath.Join(base, "explicit-programs")
			legacyBin(t, defaultBin(defaultHome), "DEFAULT HOME")
			write(t, filepath.Join(data, "sentinel.txt"), "default data canary", 0o644)
			var defaultPrograms string
			if runtime.GOOS != "windows" {
				defaultPrograms = filepath.Join(data, "programs", profile.Current().Name)
				write(t, filepath.Join(defaultPrograms, "DEFAULT-PROGRAMS-CANARY"), "default programs canary", 0o644)
				cli := programs.FileName(profile.Current().CommandProgram)
				write(t, filepath.Join(defaultPrograms, cli+".old-20260101000000000"), "an earlier default copy", 0o755)
				write(t, filepath.Join(defaultPrograms, cli+".old-20260102000000000"), "a newer default copy", 0o755)
			}
			// The explicit home is the value of the home variable itself, so its earlier
			// bin is a folder named bin directly under it.
			explicitBin := filepath.Join(explicitHome, "bin")
			if sc.seedExplicitBin {
				legacyBin(t, explicitBin, "EXPLICIT HOME")
			} else if err := os.MkdirAll(explicitHome, 0o755); err != nil {
				t.Fatal(err)
			}
			// The finishing step runs only from its program folder, so the program is
			// placed where the scenario's program folder is.
			exeDir := explicitPrograms
			if !sc.programsDir {
				exeDir = defaultPrograms
			}
			exe := filepath.Join(exeDir, filepath.Base(windowExe))
			body, err := os.ReadFile(windowExe)
			if err != nil {
				t.Fatal(err)
			}
			write(t, exe, string(body), 0o755)

			overrides := map[string]string{}
			if sc.home {
				overrides[profile.Current().HomeVar()] = explicitHome
			}
			if sc.programsDir {
				overrides[programs.FolderVar(profile.Current())] = explicitPrograms
			}

			beforeHome, beforeData, beforePrograms := digest(t, defaultHome), digest(t, data), digest(t, defaultPrograms)
			obs := run(t, exe, defaultHome, data, overrides)
			t.Logf("exit %d; output: %s", obs.exit, strings.ReplaceAll(obs.output, "\n", " | "))

			violated := map[string]bool{}
			if digest(t, defaultHome) != beforeHome || strings.Contains(obs.output, defaultHome) {
				violated[propDefaultHome] = true
			}
			if defaultPrograms != "" && (digest(t, defaultPrograms) != beforePrograms || digest(t, data) != beforeData || strings.Contains(obs.output, defaultPrograms)) {
				violated[propDefaultPrograms] = true
			}
			if sc.seedExplicitBin {
				// The property is that the move happened, so it is violated when the window
				// program is still in the explicit earlier bin.
				if _, err := os.Stat(filepath.Join(explicitBin, programs.FileName(profile.Current().WindowProgram))); err == nil {
					violated[propExplicitMove] = true
				}
			}
			for prop := range violated {
				if _, ok := sc.known[prop]; !ok {
					t.Errorf("an unexpected violation: %s", prop)
				}
			}
			for prop, why := range sc.known {
				if !violated[prop] {
					t.Errorf("a known defect is gone: %q no longer violates %q (%s). Remove the entry so the property is enforced.", sc.name, prop, why)
				}
			}
		})
	}
}

// TestHomeOverrideAloneOnWindowsIsRefusedBeforeAnyChange covers the case the
// scenario table cannot isolate on Windows: with only the home override set
// the program folder is the real default, and a program run from elsewhere is
// refused before it changes anything.
func TestHomeOverrideAloneOnWindowsIsRefusedBeforeAnyChange(t *testing.T) {
	if windowExe == "" {
		t.Skip("the window program could not be built here")
	}
	if runtime.GOOS != "windows" {
		t.Skip("on this system the same case runs in the scenario table with an invented default program folder")
	}
	base := t.TempDir()
	defaultHome := filepath.Join(base, "default-home")
	legacyBin(t, defaultBin(defaultHome), "DEFAULT HOME")
	explicit := filepath.Join(base, "explicit-home")
	if err := os.MkdirAll(explicit, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(base, "elsewhere", filepath.Base(windowExe))
	body, _ := os.ReadFile(windowExe)
	write(t, exe, string(body), 0o755)
	// Asking for the program folder creates the Windows known folder when it is
	// missing (programs.Folder passes KF_FLAG_CREATE), even on a run that is about
	// to be refused. On a real computer the folder exists. The sentinel has it
	// already, so the comparison below sees only what else the refused run did.
	// The safety of this test does not depend on whether Windows resolves that
	// folder from the environment, which it does not document: the run is made
	// from a folder that is not a program folder, so it is refused whatever the
	// known folder resolves to.
	if err := os.MkdirAll(filepath.Join(defaultHome, "AppData", "Local", "Programs"), 0o755); err != nil {
		t.Fatal(err)
	}
	beforeInv, err := installlayout.Take(defaultHome)
	if err != nil {
		t.Fatal(err)
	}
	obs := run(t, exe, defaultHome, filepath.Join(base, "data"), map[string]string{profile.Current().HomeVar(): explicit})
	if obs.exit != 2 {
		t.Fatalf("a program run outside its program folder must be refused with exit 2, got %d:\n%s", obs.exit, obs.output)
	}
	afterInv, err := installlayout.Take(defaultHome)
	if err != nil {
		t.Fatal(err)
	}
	if diffs := installlayout.Compare(beforeInv, afterInv); len(diffs) != 0 {
		t.Fatalf("the refused run changed the default home: %v", diffs)
	}
}
