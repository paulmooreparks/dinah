package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"studio/internal/installlayout"
	"studio/internal/profile"
)

// bundleRun is what the macOS rehearsal needs from the shared harness.
type bundleRun struct {
	pkg, store, report, verifier, work, bundleID string
	r                                            *receipt
	add                                          func(name string, ok bool, detail string)
	finish                                       func() error
}

// runBundle rehearses a forced rollback of the macOS installation, which is one
// signed application bundle with the command line and the relay inside it. The
// layout is the macOS layout the design document describes: the bundle is replaced and
// restored as one unit, recovery copies live under an Application Support
// folder named for the bundle's identifier and never inside the bundle, and the
// installed command line's path is shown without changing any shell setting.
//
// The folders are explicit stand-ins for the person's Applications and home
// folders, so the rehearsal touches nothing else on the machine. The new release
// is a real, validly signed bundle that differs from the previous one by a file
// and a fresh ad hoc signature, because only one build exists and an edited
// bundle would not pass its signature.
func runBundle(b bundleRun) error {
	r, add := b.r, b.add
	r.Evidence = "simulation: the new release is the previous bundle with one added file and a fresh ad hoc signature, and the conversion is simulated; this is not the real packaged gate, which must run the real installer entry"
	r.NotAttempted = append(r.NotAttempted, "the real installer entry, which does not exist yet", "a graphical launch of the window program", "the real Applications and Application Support folders of the machine")

	if b.bundleID == "" {
		return errors.New("the bundle identifier the product is expected to have is required with -bundle-id")
	}
	a, err := installlayout.Current(installlayout.WithExclusion(rehearsalExclusion{}))
	if err != nil {
		return err
	}
	prof := profile.Current()
	apps := filepath.Join(b.work, "Applications")
	home := filepath.Join(b.work, "home")
	bundleName := prof.Name + ".app"
	pkgBundle := filepath.Join(b.pkg, bundleName)
	installed := filepath.Join(apps, bundleName)

	// The previous release is the package as shipped.
	if err := os.MkdirAll(apps, 0o755); err != nil {
		return err
	}
	if err := a.CopyItem(pkgBundle, installed); err != nil {
		add("lay out the previous bundle", false, err.Error())
		return b.finish()
	}
	add("lay out the previous bundle", true, "copied with the platform's own copy tool")

	recovery, err := installlayout.BundleRecoveryFolder(installed, home, b.bundleID)
	if err != nil {
		add("name the recovery folder from the bundle identifier", false, err.Error())
		return b.finish()
	}
	r.RecoveryFolderKind = filepath.ToSlash(strings.TrimPrefix(recovery, home+string(filepath.Separator)))
	inside := !strings.HasPrefix(recovery, installed+string(filepath.Separator))
	add("the recovery folder is under Application Support and not inside the bundle", inside && strings.Contains(r.RecoveryFolderKind, "Library/Application Support/"), r.RecoveryFolderKind)

	// The store pair.
	liveStore := filepath.Join(b.work, "profile")
	if err := a.CopyItem(b.store, liveStore); err != nil {
		add("copy the invented store", false, err.Error())
		return b.finish()
	}
	if err := verifyStore(b.verifier, b.report, liveStore); err != nil {
		add("the invented store verifies before anything changes", false, err.Error())
		return b.finish()
	}
	storeAdapter, storeRoot, err := installlayout.ForStore(liveStore, installlayout.WithExclusion(rehearsalExclusion{}))
	if err != nil {
		return err
	}
	progBackup, storeBackup := filepath.Join(recovery, "generation-1"), filepath.Join(b.work, "backup-store")
	progInv, err := a.Snapshot(apps, progBackup)
	if err != nil {
		add("back up the bundle", false, err.Error())
		return b.finish()
	}
	storeInv, err := storeAdapter.Snapshot(storeRoot, storeBackup)
	if err != nil {
		add("back up the store", false, err.Error())
		return b.finish()
	}
	r.Pair.Generation = "rehearsal-" + progInv.Digest()[:12]
	r.Pair.ProgramsDigest, r.Pair.StoreDigest = progInv.Digest(), storeInv.Digest()
	rep, err := a.Verify(apps, progBackup)
	add("the previous bundle passes its signature check and matches its backup", err == nil && rep.Passed, fmt.Sprint(rep.Checks))
	for _, c := range rep.Checks {
		if strings.HasPrefix(c.Name, "signature") {
			r.SignatureChecks = append(r.SignatureChecks, fmt.Sprintf("previous bundle: %s passed=%v %s", c.Name, c.Passed, c.Detail))
		}
	}

	// A new release: a real, validly signed bundle that is not the previous one.
	newRoot := filepath.Join(b.work, "new-release")
	if err := os.MkdirAll(newRoot, 0o755); err != nil {
		return err
	}
	newBundle := filepath.Join(newRoot, bundleName)
	if err := a.CopyItem(pkgBundle, newBundle); err != nil {
		add("make the new release", false, err.Error())
		return b.finish()
	}
	if err := os.WriteFile(filepath.Join(newBundle, "Contents", "Resources", "rehearsal-new-release.txt"), []byte("a file only the new release has"), 0o644); err != nil {
		add("make the new release", false, err.Error())
		return b.finish()
	}
	if out, err := exec.Command("codesign", "--force", "--deep", "--sign", "-", newBundle).CombinedOutput(); err != nil {
		add("sign the new release", false, fmt.Sprintf("%v: %s", err, out))
		return b.finish()
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", newBundle).CombinedOutput(); err != nil {
		add("the new release passes its signature check", false, fmt.Sprintf("%v: %s", err, out))
		return b.finish()
	}
	r.SignatureChecks = append(r.SignatureChecks, "new release: codesign --verify --deep --strict passed")
	add("the new release is signed and verifies", true, "")

	// A bundle that fails its signature is refused and the installed bundle is untouched.
	damaged := filepath.Join(b.work, "damaged-release", bundleName)
	if err := a.CopyItem(pkgBundle, damaged); err != nil {
		return err
	}
	exe := filepath.Join(damaged, "Contents", "MacOS", prof.WindowProgram)
	if f, err := os.OpenFile(exe, os.O_RDWR, 0); err == nil {
		_, _ = f.WriteAt([]byte{0x58}, 4096)
		f.Close()
	}
	refusal := a.InstallBundle(damaged, apps)
	same, _ := a.Verify(apps, progBackup)
	add("a bundle that fails its signature is refused and the installed bundle is unchanged", refusal != nil && same.Passed, fmt.Sprint(refusal))

	// The replacement, as one unit.
	if err := a.InstallBundle(newBundle, apps); err != nil {
		add("replace the bundle as one unit", false, err.Error())
		return b.finish()
	}
	_, newFile := os.Stat(filepath.Join(installed, "Contents", "Resources", "rehearsal-new-release.txt"))
	left := 0
	for _, suffix := range []string{".installing", ".replaced"} {
		if _, err := os.Lstat(installed + suffix); err == nil {
			left++
		}
	}
	add("the bundle was replaced whole and no temporary copy was left", newFile == nil && left == 0, "")
	after, _ := a.Verify(apps, progBackup)
	add("the replaced bundle no longer matches the previous one", !after.Passed, "")

	// The simulated conversion, which the independent verifier must see.
	if err := damageStore(liveStore); err != nil {
		add("simulate the conversion", false, err.Error())
		return b.finish()
	}
	add("the converted store fails the independent verifier", verifyStore(b.verifier, b.report, liveStore) != nil, "negative control")

	// The forced rollback of both halves of the pair, from the recovery folder.
	if err := a.Restore(progBackup, apps); err != nil {
		add("restore the bundle", false, err.Error())
		return b.finish()
	}
	if err := storeAdapter.Restore(storeBackup, storeRoot); err != nil {
		add("restore the store", false, err.Error())
		return b.finish()
	}
	pr, err := a.Verify(apps, progBackup)
	add("the restored bundle matches the previous inventory and passes its signature check", err == nil && pr.Passed && pr.InstalledDigest == r.Pair.ProgramsDigest, fmt.Sprint(pr.Differences))
	for _, c := range pr.Checks {
		if strings.HasPrefix(c.Name, "signature") {
			r.SignatureChecks = append(r.SignatureChecks, fmt.Sprintf("restored bundle: %s passed=%v %s", c.Name, c.Passed, c.Detail))
		}
	}
	_, newGone := os.Stat(filepath.Join(installed, "Contents", "Resources", "rehearsal-new-release.txt"))
	add("nothing of the new release is in the restored bundle", newGone != nil, "")
	sr, err := storeAdapter.Verify(storeRoot, storeBackup)
	add("the restored store matches the previous inventory", err == nil && sr.Passed && sr.InstalledDigest == r.Pair.StoreDigest, fmt.Sprint(sr.Differences))
	add("the restored store passes the independent verifier", verifyStore(b.verifier, b.report, liveStore) == nil, "")

	paths, err := a.LaunchPaths(apps)
	add("every launch path inside the restored bundle exists and is executable", err == nil, fmt.Sprint(err))
	for _, p := range paths {
		if rel, e := filepath.Rel(apps, p); e == nil {
			r.LaunchPaths = append(r.LaunchPaths, filepath.ToSlash(rel))
		}
	}

	// The installed command line's path is shown, and both forms of the command
	// line start, identify themselves and change nothing.
	cli, err := a.InstalledCLIPath(apps)
	if err != nil {
		add("show the installed command line's path", false, err.Error())
		return b.finish()
	}
	r.CLINote = installlayout.CLINote(cli)
	add("the installed command line's path is shown and no shell setting is changed", strings.Contains(r.CLINote, cli) && strings.Contains(r.CLINote, "does not change your shell settings"), r.CLINote)
	insideSmoke, err := cliSmoke(cli, filepath.Join(b.work, "smoke-home-inside"), prof.CommandProgram)
	r.CLIInsideBundle = insideSmoke
	add("the command line inside the restored bundle starts, identifies itself and changes nothing", err == nil, fmt.Sprint(err))
	standalone := filepath.Join(b.pkg, prof.CommandProgram)
	standaloneSmoke, err := cliSmoke(standalone, filepath.Join(b.work, "smoke-home-standalone"), prof.CommandProgram)
	r.CLIStandalone = standaloneSmoke
	add("the standalone command line in the distribution starts, identifies itself and changes nothing", err == nil, fmt.Sprint(err))
	r.CLISmoke = insideSmoke
	if insideSmoke != "" && standaloneSmoke != "" && insideSmoke != standaloneSmoke {
		add("both command lines report the same version", false, insideSmoke+" and "+standaloneSmoke)
	} else {
		add("both command lines report the same version", insideSmoke != "", insideSmoke)
	}

	if err := os.RemoveAll(recovery); err != nil && !errors.Is(err, os.ErrNotExist) {
		add("release the recovery generation", false, err.Error())
		return b.finish()
	}
	add("releasing the generation removes its recovery copy and leaves the bundle", func() bool { _, e := os.Stat(installed); return e == nil }(), "")
	return b.finish()
}
