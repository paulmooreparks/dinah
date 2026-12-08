package installlayout

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"studio/internal/profile"
)

// Kind says how a package item is laid out on disk.
type Kind string

const (
	// KindProgram is one executable file in the program folder.
	KindProgram Kind = "program"
	// KindBundle is a folder that must be copied whole, such as a macOS
	// application bundle with its links, permission bits and signature.
	KindBundle Kind = "bundle"
	// KindLaunchable is a file an installation generates outside the program
	// folder so that the system can start the product, such as a shortcut. It
	// is captured with its place, and its absence before an installation is
	// captured too, so a recovery can remove what the installation added.
	KindLaunchable Kind = "launchable"
	// KindLegacy is a program, or a set-aside copy of one, in the earlier home
	// folder's bin, where an earlier layout installed it and from which an
	// installation moves it into the program folder. It is captured where it is
	// so a recovery puts it back, and not only the side it moves to.
	KindLegacy Kind = "legacy"
)

// Item is one thing an installation places. PackagePath and InstallPath are
// relative and use forward slashes. A launchable also has a Location, the
// absolute place the system looks for it; its InstallPath is only the name
// under which its copy is kept in a backup.
type Item struct {
	Name        string `json:"name"`
	Kind        Kind   `json:"kind"`
	PackagePath string `json:"packagePath,omitempty"`
	InstallPath string `json:"installPath"`
	Location    string `json:"location,omitempty"`
}

// Adapter is the layout of one platform's installation. The installer's
// shared stages ask it which items an installation holds, and use it to copy
// the installed set to a backup, put the backup back, and compare what is
// installed with a backup. It never converts data and never decides when to
// recover; those are the installer's stages.
type Adapter struct {
	platform   string
	items      []Item
	copyTree   func(src, dst string) error
	signature  func(path string) error // nil where the platform has no signature to check
	relay      string                  // the relay program's name inside a bundle, from the profile
	command    string                  // the command line's name inside a bundle, from the profile
	exclusion  Exclusion
	legacy     string   // the earlier home folder's bin, when the layout covers it
	legacyAlso []string // further files the installation moves from there

	remove         func(path string) error  // a test seam that makes a removal fail
	betweenRenames func(staged, dst string) // a test seam that stands in for a process stopped between the two renames
}

// Exclusion is the proof, supplied by the installer's transaction, that
// nothing else is using the programs or the store while they are copied or
// replaced. Establishing exclusive access is the transaction's work and cannot
// be done here: a count of running processes or a copy that succeeded does not
// prove it. The adapter therefore refuses every operation that copies or
// changes the programs unless an Exclusion is supplied and says it is held.
type Exclusion interface {
	// Held returns nil while exclusive access is held, and an error otherwise.
	Held() error
}

// ErrExclusionRequired is returned when an operation that copies or changes
// programs is attempted without proof that exclusive access is held.
var ErrExclusionRequired = errors.New("exclusive access to the programs and the store is not established, so nothing is copied or changed")

// WithExclusion supplies the proof of exclusive access that Snapshot, Restore
// and the retention operations require.
func WithExclusion(e Exclusion) Option {
	return func(a *Adapter) error {
		if e == nil {
			return errors.New("an exclusion must not be nil")
		}
		a.exclusion = e
		return nil
	}
}

func (a *Adapter) requireExclusion() error {
	if a.exclusion == nil {
		return ErrExclusionRequired
	}
	if err := a.exclusion.Held(); err != nil {
		return fmt.Errorf("%w: %v", ErrExclusionRequired, err)
	}
	return nil
}

// Option adds to a layout what only the caller knows: the stand-alone
// programs a product installs beside its window program, and the launchables
// its installation generates.
type Option func(*Adapter) error

// WithPrograms adds programs, by name without extension, that an installation
// places in the program folder, such as the document applications. The
// product defines them, so the caller passes them in.
func WithPrograms(names ...string) Option {
	return func(a *Adapter) error {
		for _, name := range names {
			if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\:`) {
				return fmt.Errorf("%q is not a program name", name)
			}
			a.items = append(a.items, a.program(name))
		}
		return nil
	}
}

// WithLaunchable adds a generated launchable at an absolute location. The
// label names it in backups and receipts and must be a plain name.
func WithLaunchable(label, location string) Option {
	return func(a *Adapter) error {
		if label == "" || filepath.Base(label) != label || strings.ContainsAny(label, `/\:`) {
			return fmt.Errorf("%q is not a launchable label", label)
		}
		if !filepath.IsAbs(location) {
			return fmt.Errorf("the launchable %s needs an absolute location", label)
		}
		a.items = append(a.items, Item{Name: label, Kind: KindLaunchable, InstallPath: "launchables/" + label, Location: location})
		return nil
	}
}

func (a *Adapter) program(name string) Item {
	file := name
	if a.platform == "windows" {
		file += ".exe"
	}
	return Item{Name: name, Kind: KindProgram, PackagePath: file, InstallPath: file}
}

// ForPlatform returns the adapter for "windows", "linux" or "darwin" for the
// product this build is.
func ForPlatform(goos string, opts ...Option) (*Adapter, error) {
	return ForProfile(goos, profile.Current(), opts...)
}

// ForProfile returns the adapter for a platform and a product. The programs
// and the application bundle are named from the profile, so no product name
// is spelled here.
func ForProfile(goos string, p profile.Profile, opts ...Option) (*Adapter, error) {
	a := &Adapter{platform: goos, copyTree: newCopier(goos), signature: newSignatureCheck(goos), relay: p.RelayProgram, command: p.CommandProgram}
	switch goos {
	case "windows", "linux":
		a.items = append(a.items, a.program(p.CommandProgram), a.program(p.WindowProgram))
		if p.RelayProgram != "" {
			a.items = append(a.items, a.program(p.RelayProgram))
		}
	case "darwin":
		bundle := p.Name + ".app"
		// The bundle is the whole installation on macOS: the window, the relay and
		// the command line are packaged inside it before it is signed, and it is
		// replaced and restored as one unit. The standalone command line that the
		// distribution also carries for existing callers is not installed here.
		a.items = append(a.items, Item{Name: bundle, Kind: KindBundle, PackagePath: bundle, InstallPath: bundle})
	default:
		return nil, fmt.Errorf("no package layout is defined for %q", goos)
	}
	for _, opt := range opts {
		if err := opt(a); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Current returns the adapter for the system the program is running on.
func Current(opts ...Option) (*Adapter, error) { return ForPlatform(runtime.GOOS, opts...) }

// Platform is the system this layout describes.
func (a *Adapter) Platform() string { return a.platform }

// ProgramSet lists the items an installation of this layout places.
func (a *Adapter) ProgramSet() []Item { return append([]Item(nil), a.items...) }

const snapshotFile = ".installlayout-snapshot.json"

// snapshotRecord is written beside a backup. It lists the exact items that
// were captured, so a restore puts back the set that was there and does not
// depend on what the adapter is configured with later. It lets a restore
// refuse a backup that no longer matches what was copied, and tells it which
// items were not present when the backup was made.
type snapshotRecord struct {
	Version   int       `json:"version"`
	Platform  string    `json:"platform"`
	Items     []Item    `json:"items"`
	Absent    []string  `json:"absent"`
	Inventory Inventory `json:"inventory"`
	Digest    string    `json:"digest"`
}

// ErrBackupDamaged is returned when a backup no longer matches the inventory
// recorded when it was made. A restore must not use such a backup.
var ErrBackupDamaged = errors.New("the backup does not match the inventory recorded when it was made")

// where is the place of an item under root. A backup keeps every item under
// its InstallPath; an installed launchable lives at its Location.
func where(item Item, root string, installed bool) string {
	if installed && (item.Kind == KindLaunchable || item.Kind == KindLegacy) {
		return item.Location
	}
	return filepath.Join(root, filepath.FromSlash(item.InstallPath))
}

// takeItems inventories the given items, naming each entry by its install
// path so inventories of the installed set and of a backup compare. An item
// that does not exist is listed as absent and is not an error.
func takeItems(items []Item, root string, installed bool) (Inventory, []string, error) {
	inv := Inventory{Version: 1, Platform: runtime.GOOS}
	var absent []string
	for _, item := range items {
		path := where(item, root, installed)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			absent = append(absent, item.InstallPath)
			continue
		}
		if err != nil {
			return inv, nil, err
		}
		entry, err := describe(path, item.InstallPath, info)
		if err != nil {
			return inv, nil, err
		}
		inv.Entries = append(inv.Entries, entry)
		if info.IsDir() {
			sub, err := Take(path)
			if err != nil {
				return inv, nil, err
			}
			for _, e := range sub.Entries {
				e.Path = item.InstallPath + "/" + e.Path
				inv.Entries = append(inv.Entries, e)
			}
		}
	}
	sortEntries(inv.Entries)
	return inv, absent, nil
}

// Snapshot copies the installed items found under programs into dest, which
// must be new or empty, and writes the record that Restore and Verify read.
// An item that is not installed is not an error: it is recorded as absent, so
// restoring the backup of a first installation removes what the installation
// added. It returns the inventory of what was copied.
func (a *Adapter) Snapshot(programs, dest string) (Inventory, error) {
	if err := a.requireExclusion(); err != nil {
		return Inventory{}, err
	}
	if err := requireNewFolder(dest); err != nil {
		return Inventory{}, err
	}
	items, err := a.snapshotItems()
	if err != nil {
		return Inventory{}, err
	}
	before, absent, err := takeItems(items, programs, true)
	if err != nil {
		return before, err
	}
	for _, item := range items {
		src := where(item, programs, true)
		if _, err := os.Lstat(src); errors.Is(err, os.ErrNotExist) {
			continue
		}
		target := where(item, dest, false)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return before, err
		}
		if err := a.copyTree(src, target); err != nil {
			return before, fmt.Errorf("copying %s: %w", item.Name, err)
		}
	}
	copied, _, err := takeItems(items, dest, false)
	if err != nil {
		return before, err
	}
	if diffs := Compare(before, copied); len(diffs) != 0 {
		return before, fmt.Errorf("the copy does not match the installed programs: %s %s", diffs[0].Path, diffs[0].Reason)
	}
	rec := snapshotRecord{Version: 1, Platform: a.platform, Items: items, Absent: absent, Inventory: before, Digest: before.Digest()}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return before, err
	}
	return before, os.WriteFile(filepath.Join(dest, snapshotFile), append(data, '\n'), 0o600)
}

func requireNewFolder(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(dir, 0o700)
	}
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("the backup folder must be new or empty")
	}
	return nil
}

func (a *Adapter) readSnapshot(snapshot string) (snapshotRecord, error) {
	var rec snapshotRecord
	raw, err := os.ReadFile(filepath.Join(snapshot, snapshotFile))
	if err != nil {
		return rec, fmt.Errorf("%w: no record: %v", ErrBackupDamaged, err)
	}
	if err = json.Unmarshal(raw, &rec); err != nil || rec.Version != 1 || rec.Platform != a.platform || len(rec.Items) == 0 {
		return rec, fmt.Errorf("%w: the record is unreadable or belongs to another platform", ErrBackupDamaged)
	}
	if rec.Digest != rec.Inventory.Digest() {
		return rec, fmt.Errorf("%w: the record's own digest is wrong", ErrBackupDamaged)
	}
	now, _, err := takeItems(rec.Items, snapshot, false)
	if err != nil {
		return rec, err
	}
	if diffs := Compare(rec.Inventory, now); len(diffs) != 0 {
		return rec, fmt.Errorf("%w: %s %s", ErrBackupDamaged, diffs[0].Path, diffs[0].Reason)
	}
	return rec, nil
}

// CheckSnapshot reports whether a backup still matches its record, without
// touching the installed programs. An installer calls it before it replaces
// anything, so a damaged backup stops the installation instead of being found
// when a recovery needs it.
func (a *Adapter) CheckSnapshot(snapshot string) error {
	_, err := a.readSnapshot(snapshot)
	return err
}

// Restore puts the backed-up items back and removes the items that were not
// present when the backup was made. It checks the backup against its record
// first and refuses a damaged one before it touches anything. Each item is
// copied beside its place and then moved into it, so a failed copy leaves the
// installed item as it was.
func (a *Adapter) Restore(snapshot, programs string) error {
	if err := a.requireExclusion(); err != nil {
		return err
	}
	rec, err := a.readSnapshot(snapshot)
	if err != nil {
		return err
	}
	absent := map[string]bool{}
	for _, p := range rec.Absent {
		absent[p] = true
	}
	for _, item := range rec.Items {
		dst := where(item, programs, true)
		if absent[item.InstallPath] {
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		staged := dst + ".restoring"
		if err := os.RemoveAll(staged); err != nil {
			return err
		}
		if err := a.copyTree(where(item, snapshot, false), staged); err != nil {
			os.RemoveAll(staged)
			return fmt.Errorf("restoring %s: %w", item.Name, err)
		}
		if err := os.RemoveAll(dst); err != nil {
			os.RemoveAll(staged)
			return err
		}
		if err := os.Rename(staged, dst); err != nil {
			return err
		}
	}
	return nil
}

// Check is one named result of a verification.
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// Report is the result of comparing installed programs with a backup.
type Report struct {
	InstalledDigest string       `json:"installedDigest"`
	BackupDigest    string       `json:"backupDigest"`
	Differences     []Difference `json:"differences"`
	Checks          []Check      `json:"checks"`
	// RetainedCopies are set-aside and manual copies of the layout's programs
	// found in the program folder, and in the legacy folder when it is covered,
	// that the backup does not list. They are reported so they can be seen, and
	// they never count towards the comparison: a recovery is exact when the
	// backed-up set is back, however many other copies are lying beside it.
	RetainedCopies []string `json:"retainedCopies,omitempty"`
	Passed         bool     `json:"passed"`
}

// Verify compares the installed items with a backup, entry by entry, and
// checks the signature of every bundle on a system that has one. A passing
// report means the installed set is the backed-up set, including which items
// were absent, which is what a recovery has to show. The backup is checked
// against its own record first, so a damaged backup cannot make a damaged
// install look recovered.
func (a *Adapter) Verify(programs, snapshot string) (Report, error) {
	rec, err := a.readSnapshot(snapshot)
	if err != nil {
		return Report{}, err
	}
	installed, _, err := takeItems(rec.Items, programs, true)
	if err != nil {
		return Report{}, err
	}
	r := Report{InstalledDigest: installed.Digest(), BackupDigest: rec.Inventory.Digest(), Differences: Compare(rec.Inventory, installed)}
	r.Passed = len(r.Differences) == 0
	r.Checks = append(r.Checks, Check{Name: "inventory", Passed: r.Passed, Detail: fmt.Sprintf("%d differences", len(r.Differences))})
	recorded := map[string]bool{}
	for _, item := range rec.Items {
		recorded[filepath.Join(where(item, programs, true))] = true
	}
	var folders []string
	folders = append(folders, programs)
	if a.legacy != "" {
		folders = append(folders, a.legacy)
	}
	for _, dir := range folders {
		names, err := a.movable(dir, a.legacyAlso)
		if err != nil {
			return Report{}, err
		}
		for _, name := range names {
			p := filepath.Join(dir, name)
			isCopy := strings.Contains(name, ".old-") || strings.Contains(name, ".before-")
			if isCopy && !recorded[p] {
				r.RetainedCopies = append(r.RetainedCopies, p)
			}
		}
	}
	sort.Strings(r.RetainedCopies)
	for _, item := range rec.Items {
		if item.Kind != KindBundle {
			continue
		}
		path := where(item, programs, true)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if a.signature == nil {
			r.Checks = append(r.Checks, Check{Name: "signature " + item.Name, Passed: true, Detail: "not applicable on this system"})
			continue
		}
		if err := a.signature(path); err != nil {
			r.Checks = append(r.Checks, Check{Name: "signature " + item.Name, Passed: false, Detail: err.Error()})
			r.Passed = false
			continue
		}
		r.Checks = append(r.Checks, Check{Name: "signature " + item.Name, Passed: true})
	}
	return r, nil
}

// LaunchPaths lists the files that must start the product after an
// installation or a recovery: the programs, and on macOS the executable the
// bundle's property list names, found inside the bundle. A path that does not
// exist, or that is not executable where the system has execute bits, is an
// error. Launchables are not included, since the system starts them rather
// than the person.
func (a *Adapter) LaunchPaths(programs string) ([]string, error) {
	var out []string
	add := func(path string) error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a file", path)
		}
		// Execute bits exist only on the system the program runs on, so the
		// check follows that system and not the layout being described.
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			return fmt.Errorf("%s is not executable", path)
		}
		out = append(out, path)
		return nil
	}
	for _, item := range a.items {
		path := where(item, programs, true)
		switch item.Kind {
		case KindLaunchable:
			continue
		case KindBundle:
			exe, err := bundleExecutable(path)
			if err != nil {
				return nil, err
			}
			if err := add(filepath.Join(path, "Contents", "MacOS", exe)); err != nil {
				return nil, err
			}
			if a.relay != "" {
				if err := add(filepath.Join(path, "Contents", "MacOS", a.relay)); err != nil {
					return nil, err
				}
			}
			if a.command != "" {
				if err := add(filepath.Join(path, "Contents", "MacOS", a.command)); err != nil {
					return nil, err
				}
			}
		default:
			if err := add(path); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// CopyItem copies one item, or any tree, with this layout's copy primitive, so
// a caller that stages a program set uses the same copy as a backup does and a
// bundle keeps its links, permission bits and signature.
func (a *Adapter) CopyItem(src, dst string) error { return a.copyTree(src, dst) }
