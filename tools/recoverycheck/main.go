// Command recoverycheck rehearses a forced rollback of an installation that
// replaced the programs and converted the store, on a disposable machine and
// with invented data. It uses the real placement and set-aside code
// (programs.Place and the set-aside service), the platform layout adapter,
// and an independent verifier of the store, and it reads no profile or
// installed program of a person.
//
// It does not run the installer, which does not exist yet, and it does not
// convert the store: both are simulated and the receipt says so. What it
// proves is the recovery side, so the installer's stages can be held to it:
// the previous programs, the editor with its distinguishable bytes, the
// launchables and the store come back exactly, as a pair, and the set-aside
// copies a recovery generation depends on survive the sweep and a manual
// removal until the generation is released.
//
//	recoverycheck -package DIR -store DIR -report FILE -verifier PATH -work NEW-DIR -receipt NEW-FILE [-editor-name NAME]
//
// The package folder holds the programs as a package ships them (on macOS the
// application bundle and the command line). The store is a profile that the
// installerfixture command built, and the report is its report.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"studio/internal/installlayout"
	"studio/internal/profile"
	"studio/internal/programs"
)

type stage struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type receipt struct {
	Version      int      `json:"version"`
	Platform     string   `json:"platform"`
	Evidence     string   `json:"evidence"`
	Simulated    []string `json:"simulated"`
	NotAttempted []string `json:"notAttempted"`
	Stages       []stage  `json:"stages"`
	Pair         struct {
		Generation     string `json:"generation"`
		ProgramsDigest string `json:"programsDigest"`
		StoreDigest    string `json:"storeDigest"`
	} `json:"pair"`
	TracedCopies []string `json:"tracedCopies"`
	LaunchPaths  []string `json:"launchPaths"`
	CLISmoke     string   `json:"cliSmoke"`
	// The fields below are filled by the macOS bundle rehearsal only.
	CLIInsideBundle    string   `json:"cliInsideBundle,omitempty"`
	CLIStandalone      string   `json:"cliStandalone,omitempty"`
	CLINote            string   `json:"cliNote,omitempty"`
	RecoveryFolderKind string   `json:"recoveryFolder,omitempty"`
	SignatureChecks    []string `json:"signatureChecks,omitempty"`
	Passed             bool     `json:"passed"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "recoverycheck:", err)
		os.Exit(1)
	}
}

func sha(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func run() error {
	pkg := flag.String("package", "", "absolute folder holding the programs as a package ships them")
	store := flag.String("store", "", "absolute invented profile built by installerfixture")
	report := flag.String("report", "", "absolute installerfixture report for that profile")
	verifier := flag.String("verifier", "", "absolute path of the installerfixture command")
	work := flag.String("work", "", "absolute new folder for everything this check creates")
	out := flag.String("receipt", "", "absolute new JSON receipt")
	bundleID := flag.String("bundle-id", "", "the bundle identifier the product is expected to have, required on macOS")
	editorName := flag.String("editor-name", "rehearsal-editor", "name, without extension, of the invented editor program")
	flag.Parse()
	for _, p := range []*string{pkg, store, report, verifier, work, out} {
		if !filepath.IsAbs(*p) {
			return errors.New("usage: recoverycheck -package ABS -store ABS -report ABS -verifier ABS -work ABS-NEW -receipt ABS-NEW [-editor-name NAME]")
		}
	}
	if os.Getenv("CI") != "true" && os.Getenv("DINAH_REHEARSAL_DISPOSABLE") != "yes" {
		return errors.New("refusing to run: this check rewrites program and store folders and runs on a disposable machine only; set CI=true on a hosted runner")
	}
	if _, err := os.Stat(*out); err == nil {
		return errors.New("the receipt already exists and is never replaced")
	}
	if entries, err := os.ReadDir(*work); err == nil && len(entries) != 0 {
		return errors.New("the work folder must be new or empty")
	}

	r := receipt{Version: 1, Platform: runtime.GOOS, Evidence: "simulation: the editor is a copy of the command line, the installation and conversion are simulated; this is not the real packaged gate, which must use the window-derived editor and the real installer entry",
		Simulated:    []string{"the installation, by programs.Place of rotated program bytes and a damaged bundle", "the store conversion, by changing one picture file and adding a marker"},
		NotAttempted: []string{"the real installer entry, which does not exist yet", "a graphical launch of the window program"}}
	failed := false
	add := func(name string, ok bool, detail string) {
		r.Stages = append(r.Stages, stage{name, ok, detail})
		if !ok {
			failed = true
		}
	}
	finish := func() error {
		r.Passed = !failed && len(r.Stages) > 0
		data, _ := json.MarshalIndent(r, "", "  ")
		if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*out, append(data, '\n'), 0o600); err != nil {
			return err
		}
		fmt.Println(string(data))
		if !r.Passed {
			return errors.New("a stage failed")
		}
		return nil
	}

	// On macOS the installation is one signed bundle, which has its own rehearsal.
	if runtime.GOOS == "darwin" {
		return runBundle(bundleRun{pkg: *pkg, store: *store, report: *report, verifier: *verifier, work: *work, bundleID: *bundleID, r: &r, add: add, finish: finish})
	}

	// The layout: the product's programs, the editor, and two launchables, one
	// of which exists before the installation and one the installation adds.
	launch := filepath.Join(*work, "launchables")
	if err := os.MkdirAll(launch, 0o755); err != nil {
		return err
	}
	shortcut, added := filepath.Join(launch, "Start.lnk"), filepath.Join(launch, "Added.lnk")
	a, err := installlayout.Current(
		installlayout.WithExclusion(rehearsalExclusion{}),
		installlayout.WithPrograms(*editorName),
		installlayout.WithLaunchable("shortcut", shortcut),
		installlayout.WithLaunchable("added-by-install", added),
	)
	if err != nil {
		return err
	}
	prof := profile.Current()
	progDir := filepath.Join(*work, "programs")
	if err := os.MkdirAll(progDir, 0o755); err != nil {
		return err
	}
	// Local mode: the explicit folders are the only ones touched. The set-aside
	// service is given the program folder directly and reads no other.
	var progItems []installlayout.Item
	for _, it := range a.ProgramSet() {
		if it.Kind == installlayout.KindProgram && it.Name != *editorName {
			progItems = append(progItems, it)
		}
	}

	// The previous release is the package as shipped. The editor is a copy of the
	// command line, which is real, signed bytes; the new editor will be a copy of
	// another program, so the two are distinguishable and both are valid programs.
	for _, it := range a.ProgramSet() {
		if it.Kind == installlayout.KindLaunchable || it.Name == *editorName {
			continue
		}
		if err := a.CopyItem(filepath.Join(*pkg, filepath.FromSlash(it.PackagePath)), filepath.Join(progDir, filepath.FromSlash(it.InstallPath))); err != nil {
			add("lay out the previous release", false, err.Error())
			return finish()
		}
	}
	cli := filepath.Join(progDir, programs.FileName(prof.CommandProgram))
	editorPath := filepath.Join(progDir, programs.FileName(*editorName))
	if err := a.CopyItem(cli, editorPath); err != nil {
		add("lay out the previous editor", false, err.Error())
		return finish()
	}
	oldEditorHash, _ := sha(editorPath)
	if err := os.WriteFile(shortcut, []byte("shortcut of the previous release"), 0o644); err != nil {
		return err
	}
	add("lay out the previous release", true, fmt.Sprintf("%d programs and the editor", len(progItems)))

	// The store pair.
	liveStore := filepath.Join(*work, "profile")
	if err := a.CopyItem(*store, liveStore); err != nil {
		add("copy the invented store", false, err.Error())
		return finish()
	}
	if err := verifyStore(*verifier, *report, liveStore); err != nil {
		add("the invented store verifies before anything changes", false, err.Error())
		return finish()
	}
	add("the invented store verifies before anything changes", true, "")

	storeAdapter, storeRoot, err := installlayout.ForStore(liveStore, installlayout.WithExclusion(rehearsalExclusion{}))
	if err != nil {
		return err
	}
	progBackup, storeBackup := filepath.Join(*work, "backup-programs"), filepath.Join(*work, "backup-store")
	progInv, err := a.Snapshot(progDir, progBackup)
	if err != nil {
		add("back up the programs", false, err.Error())
		return finish()
	}
	storeInv, err := storeAdapter.Snapshot(storeRoot, storeBackup)
	if err != nil {
		add("back up the store", false, err.Error())
		return finish()
	}
	r.Pair.Generation = "rehearsal-" + progInv.Digest()[:12]
	r.Pair.ProgramsDigest, r.Pair.StoreDigest = progInv.Digest(), storeInv.Digest()
	add("back up the programs and the store as a pair", true, r.Pair.Generation)

	// Retention is placed before anything is replaced, so no moment exists in which
	// the previous programs' copies are unprotected.
	if err := a.HoldRecoveryCopies(progDir, r.Pair.Generation); err != nil {
		add("hold the previous programs' copies before the replacement", false, err.Error())
		return finish()
	}
	add("hold the previous programs' copies before the replacement", true, "")

	// The simulated installation.
	newSources := distinctSources(a, *pkg, progItems)
	for i, it := range progItems {
		if err := installNew(a, *pkg, progDir, it, newSources[i]); err != nil {
			add("simulate the installation", false, err.Error())
			return finish()
		}
	}
	if err := installProgram(editorPath, newSources[len(newSources)-1]); err != nil {
		add("simulate the installation of the editor", false, err.Error())
		return finish()
	}
	newEditorHash, _ := sha(editorPath)
	if err := os.WriteFile(shortcut, []byte("shortcut of the new release"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(added, []byte("added by the installation"), 0o644); err != nil {
		return err
	}
	add("the new editor has different bytes from the previous one", newEditorHash != "" && newEditorHash != oldEditorHash, "")

	// The simulated conversion, which a verifier must see.
	if err := damageStore(liveStore); err != nil {
		add("simulate the conversion", false, err.Error())
		return finish()
	}
	add("the converted store fails the independent verifier", verifyStore(*verifier, *report, liveStore) != nil, "negative control")

	// The recovery generation's set-aside copies are traced and pinned, and a
	// later installation or two make them older than the newest copies.
	// An interruption here, after the replacement and before the pinning, must
	// retain every copy: sweep with only the hold in place and count them.
	beforeSweep := countAsideCopies(progDir)
	interruptedSweep, err := programs.NewSetAsideService(progDir, programNames(a)).Sweep()
	if err != nil {
		add("an interruption before pinning retains every copy", false, err.Error())
		return finish()
	}
	add("an interruption before pinning retains every copy", countAsideCopies(progDir) == beforeSweep && interruptedSweep.Removed == 0,
		fmt.Sprintf("%d copies before and %d after a sweep", beforeSweep, countAsideCopies(progDir)))

	trace, err := a.PinRecoveryCopies(progDir, progBackup, r.Pair.Generation)
	if err != nil {
		add("trace and pin the generation's set-aside copies", false, err.Error())
		return finish()
	}
	if err := programs.ReleaseHold(progDir, r.Pair.Generation); err != nil {
		add("release the hold once the copies are pinned", false, err.Error())
		return finish()
	}
	r.TracedCopies = trace.Copies
	add("trace and pin the generation's set-aside copies", len(trace.Copies) > 0, fmt.Sprintf("%d copies, %d unmatched", len(trace.Copies), len(trace.Unmatched)))
	for round := 0; round < 2; round++ {
		for i, it := range progItems {
			if err := installNew(a, *pkg, progDir, it, newSources[(i+round+1)%len(newSources)]); err != nil {
				add("later installations", false, err.Error())
				return finish()
			}
		}
		// A real installation replaces the editor too, so the generation's copy of
		// it stops being the newest and the ordinary rules would then remove it.
		if err := installProgram(editorPath, newSources[(round+1)%len(newSources)]); err != nil {
			add("later installations of the editor", false, err.Error())
			return finish()
		}
	}
	service := programs.NewSetAsideService(progDir, programNames(a))
	sweep, err := service.Sweep()
	if err != nil {
		add("sweep with the generation pinned", false, err.Error())
		return finish()
	}
	allSurvive := true
	for _, c := range trace.Copies {
		if _, err := os.Lstat(filepath.Join(progDir, c)); err != nil {
			allSurvive = false
		}
	}
	if runtime.GOOS == "windows" {
		add("every pinned copy survives the sweep", allSurvive, fmt.Sprintf("sweep removed %d other copies", sweep.Removed))
	} else {
		// A sweep removes nothing where the set-aside service does not support
		// removal, so every copy surviving would prove nothing.
		r.NotAttempted = append(r.NotAttempted, "every pinned copy survives the sweep: the set-aside service removes copies only on Windows")
	}
	refused := false
	if len(trace.Copies) > 0 {
		list, err := service.List()
		if err == nil {
			for _, item := range list.Items {
				if item.Name == trace.Copies[0] {
					res, err := service.Remove(programs.RemoveSetAsideInput{IDs: []string{item.ID}})
					refused = err == nil && len(res.Items) == 1 && res.Items[0].State == "refused" && res.Items[0].ReasonCode == "pinned_for_recovery"
				}
			}
		}
	}
	if runtime.GOOS == "windows" {
		add("a manual removal of a pinned copy is refused", refused, "")
	} else {
		// Elsewhere the service reports every copy as unsupported, so a refusal
		// for a pin cannot be told from a refusal for the system. The check is
		// recorded as not applicable and counts as neither a pass nor a failure.
		r.NotAttempted = append(r.NotAttempted, "a manual removal of a pinned copy is refused: the set-aside service removes copies only on Windows")
	}

	// The forced rollback, of both halves of the pair.
	if err := a.Restore(progBackup, progDir); err != nil {
		add("restore the programs", false, err.Error())
		return finish()
	}
	if err := storeAdapter.Restore(storeBackup, storeRoot); err != nil {
		add("restore the store", false, err.Error())
		return finish()
	}
	pr, err := a.Verify(progDir, progBackup)
	add("the restored programs match the previous inventory", err == nil && pr.Passed && pr.InstalledDigest == r.Pair.ProgramsDigest, fmt.Sprint(pr.Differences))
	sr, err := storeAdapter.Verify(storeRoot, storeBackup)
	add("the restored store matches the previous inventory", err == nil && sr.Passed && sr.InstalledDigest == r.Pair.StoreDigest, fmt.Sprint(sr.Differences))
	add("the restored store passes the independent verifier", verifyStore(*verifier, *report, liveStore) == nil, "")
	restoredEditor, _ := sha(editorPath)
	add("the restored editor has the previous bytes, not the new ones", restoredEditor == oldEditorHash && restoredEditor != newEditorHash, "")
	if b, err := os.ReadFile(shortcut); err == nil {
		add("the restored launchable is the previous one", string(b) == "shortcut of the previous release", "")
	}
	_, addedErr := os.Lstat(added)
	add("the launchable the installation added is gone", errors.Is(addedErr, os.ErrNotExist), "")

	paths, err := a.LaunchPaths(progDir)
	add("every launch path exists and is executable", err == nil, fmt.Sprint(err))
	for _, p := range paths {
		if rel, e := filepath.Rel(progDir, p); e == nil {
			r.LaunchPaths = append(r.LaunchPaths, filepath.ToSlash(rel))
		}
	}
	smoke, err := cliSmoke(cli, filepath.Join(*work, "smoke-home"), prof.CommandProgram)
	r.CLISmoke = smoke
	add("the restored command line starts, identifies itself and changes nothing", err == nil, fmt.Sprint(err))

	// Releasing the generation returns its copies to the ordinary rules.
	if err := programs.UnpinSetAside(progDir, r.Pair.Generation); err != nil {
		add("release the generation", false, err.Error())
		return finish()
	}
	_, err = service.Sweep()
	released := err == nil
	for _, c := range trace.Copies {
		if _, e := os.Lstat(filepath.Join(progDir, c)); e == nil {
			released = false
		}
	}
	if runtime.GOOS == "windows" {
		add("released copies follow the ordinary rules again", released, "")
	} else {
		r.NotAttempted = append(r.NotAttempted, "released copies follow the ordinary rules again: the set-aside service removes copies only on Windows")
	}
	return finish()
}

// distinctSources picks, for each program, the bytes of another real
// executable from the package, so the new release differs from the previous
// one in every program and no executable is ever edited, which would break a
// signature. The last entry is the new editor's source.
func distinctSources(a *installlayout.Adapter, pkg string, items []installlayout.Item) []string {
	var pool []string
	for _, it := range items {
		pool = append(pool, filepath.Join(pkg, filepath.FromSlash(it.PackagePath)))
	}
	if runtime.GOOS == "darwin" {
		// A bundle's executables are further distinct, real programs.
		for _, it := range a.ProgramSet() {
			if it.Kind == installlayout.KindBundle {
				entries, _ := os.ReadDir(filepath.Join(pkg, filepath.FromSlash(it.PackagePath), "Contents", "MacOS"))
				for _, e := range entries {
					pool = append(pool, filepath.Join(pkg, filepath.FromSlash(it.PackagePath), "Contents", "MacOS", e.Name()))
				}
			}
		}
	}
	hash := map[string]string{}
	for _, p := range pool {
		hash[p], _ = sha(p)
	}
	pick := func(own string) string {
		for _, p := range pool {
			if hash[p] != own {
				return p
			}
		}
		return pool[0]
	}
	var out []string
	for _, it := range items {
		out = append(out, pick(hash[filepath.Join(pkg, filepath.FromSlash(it.PackagePath))]))
	}
	// The editor is the command line's copy in the previous release.
	own := hash[filepath.Join(pkg, filepath.FromSlash(items[0].PackagePath))]
	for _, it := range items {
		if strings.HasPrefix(it.Name, profile.Current().CommandProgram) && !strings.Contains(it.Name, "-") {
			own = hash[filepath.Join(pkg, filepath.FromSlash(it.PackagePath))]
		}
	}
	return append(out, pick(own))
}

// installNew places the new bytes of one program as the installer places a
// program, so the old program is set aside as the real code sets it aside.
func installNew(a *installlayout.Adapter, pkg, progDir string, it installlayout.Item, source string) error {
	return installProgram(filepath.Join(progDir, filepath.FromSlash(it.InstallPath)), source)
}

func installProgram(dst, source string) error {
	time.Sleep(3 * time.Millisecond) // a distinct set-aside stamp for every placement
	return programs.Place(source, dst)
}

// damageStore stands in for a conversion: it changes the content of one
// picture file and adds a marker file, either of which the independent
// verifier must notice.
func damageStore(store string) error {
	entries, err := os.ReadDir(filepath.Join(store, "pictures"))
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("the invented store has no pictures to change: %v", err)
	}
	path := filepath.Join(store, "pictures", entries[0].Name())
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	_, werr := f.WriteAt([]byte{0xFF}, 100)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	return os.WriteFile(filepath.Join(store, "converted.marker"), []byte("x"), 0o600)
}

func verifyStore(verifier, report, store string) error {
	cmd := exec.Command(verifier, "-verify", report, "-profile", store)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("verifier: %w", err)
	}
	return nil
}

// cliSmoke starts the restored command line with an empty home folder, asks
// it for its version and identity, and checks that the home folder is still
// empty. Neither command writes anything, and the check proves it.
func cliSmoke(cli, home, program string) (string, error) {
	if err := os.MkdirAll(home, 0o755); err != nil {
		return "", err
	}
	env := append(os.Environ(), prof().HomeVar()+"="+home)
	run := func(args ...string) (string, error) {
		cmd := exec.Command(cli, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	version, err := run("version")
	if err != nil {
		return "", fmt.Errorf("version: %w: %s", err, version)
	}
	if !strings.HasPrefix(version, program) {
		return version, fmt.Errorf("version output %q does not start with %q", version, program)
	}
	identity, err := run(programs.IdentityCommand)
	if err != nil {
		return version, fmt.Errorf("identity: %w: %s", err, identity)
	}
	if _, err := programs.ParseIdentity(identity); err != nil {
		return version, fmt.Errorf("identity line: %w", err)
	}
	left, err := os.ReadDir(home)
	if err != nil {
		return version, err
	}
	if len(left) != 0 {
		return version, fmt.Errorf("the command line wrote %d entries into the home folder", len(left))
	}
	return version, nil
}

func prof() profile.Profile { return profile.Current() }

// rehearsalExclusion is the proof of exclusive access this check supplies. It
// is true only because the check runs on a disposable machine where nothing
// else uses the program or store folders, and it proves nothing about a real
// installation. The installer's own transaction must establish and supply the
// real proof, and a process census or a successful copy does not do that.
type rehearsalExclusion struct{}

func (rehearsalExclusion) Held() error { return nil }

// countAsideCopies counts the set-aside copies in a program folder.
func countAsideCopies(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return -1
	}
	n := 0
	for _, e := range entries {
		if strings.Contains(e.Name(), ".old-") || strings.Contains(e.Name(), ".before-") {
			n++
		}
	}
	return n
}

// programNames lists the program names, without extension, of a layout, as the
// set-aside service takes them.
func programNames(a *installlayout.Adapter) []string {
	var out []string
	for _, it := range a.ProgramSet() {
		if it.Kind == installlayout.KindProgram {
			out = append(out, it.Name)
		}
	}
	return out
}
