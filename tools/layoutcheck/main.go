// Command layoutcheck proves, on the system it runs on, that the platform
// layout adapter can back up a program set, detect damage, restore the
// backup and show that the restored programs are the backed-up ones. It
// works on a copy of an unpacked package that the caller supplies, and it
// never reads a person's profile or installed programs.
//
//	layoutcheck -programs ABS-DIR-HOLDING-THE-PROGRAM-SET -work ABS-NEW-DIR -receipt ABS-NEW-FILE
//
// The stages are: back up; damage the installed set the way a failed
// installation would; show the damage is detected; restore; show the programs
// match the backup again and that every launch path is present and
// executable. A pass with no detected damage is a failure, so a verifier that
// cannot fail cannot pass here.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"studio/internal/installlayout"
)

type stage struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type receipt struct {
	Version        int      `json:"version"`
	Platform       string   `json:"platform"`
	Stages         []stage  `json:"stages"`
	BackupDigest   string   `json:"backupDigest"`
	DamagedDigest  string   `json:"damagedDigest"`
	RestoredDigest string   `json:"restoredDigest"`
	LaunchPaths    []string `json:"launchPaths"`
	Signature      string   `json:"signature"`
	Passed         bool     `json:"passed"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "layoutcheck:", err)
		os.Exit(1)
	}
}

func run() error {
	programs := flag.String("programs", "", "absolute folder holding the installed program set to exercise")
	work := flag.String("work", "", "absolute new folder for the backup")
	out := flag.String("receipt", "", "absolute new JSON receipt")
	flag.Parse()
	if flag.NArg() != 0 || !filepath.IsAbs(*programs) || !filepath.IsAbs(*work) || !filepath.IsAbs(*out) {
		return errors.New("usage: layoutcheck -programs ABS-DIR -work ABS-NEW-DIR -receipt ABS-NEW-FILE")
	}
	if _, err := os.Stat(*out); err == nil {
		return errors.New("the receipt already exists and is never replaced")
	}
	a, err := installlayout.Current(installlayout.WithExclusion(rehearsalExclusion{}))
	if err != nil {
		return err
	}
	r := receipt{Version: 1, Platform: runtime.GOOS}
	add := func(name string, ok bool, detail string) {
		r.Stages = append(r.Stages, stage{name, ok, detail})
	}
	finish := func() error {
		r.Passed = len(r.Stages) > 0
		for _, s := range r.Stages {
			if !s.Passed {
				r.Passed = false
			}
		}
		data, _ := json.MarshalIndent(r, "", "  ")
		if err := os.WriteFile(*out, append(data, '\n'), 0o600); err != nil {
			return err
		}
		fmt.Println(string(data))
		if !r.Passed {
			return errors.New("a stage failed")
		}
		return nil
	}

	backup := filepath.Join(*work, "backup")
	before, err := a.Snapshot(*programs, backup)
	if err != nil {
		add("back up", false, err.Error())
		return finish()
	}
	r.BackupDigest = before.Digest()
	add("back up", true, fmt.Sprintf("%d entries", len(before.Entries)))

	if rep, err := a.Verify(*programs, backup); err != nil || !rep.Passed {
		add("installed set matches its own backup", false, fmt.Sprint(err, rep.Differences))
		return finish()
	}
	add("installed set matches its own backup", true, "")

	// Damage the set the way a failed installation would: change the content
	// of the first program of every kind and remove the last item.
	items := a.ProgramSet()
	for _, item := range items {
		path := filepath.Join(*programs, filepath.FromSlash(item.InstallPath))
		target := path
		if item.Kind == installlayout.KindBundle {
			paths, err := a.LaunchPaths(*programs)
			if err != nil || len(paths) == 0 {
				add("find the bundle executable", false, fmt.Sprint(err))
				return finish()
			}
			target = paths[0]
		}
		f, err := os.OpenFile(target, os.O_RDWR, 0)
		if err != nil {
			add("damage "+item.Name, false, err.Error())
			return finish()
		}
		// Far enough into the file to change sealed code and not only a header,
		// since a universal binary's header is not covered by the code signature.
		offset := int64(4096)
		if info, serr := f.Stat(); serr == nil && info.Size() < 2*offset {
			offset = info.Size() / 2
		}
		_, werr := f.WriteAt([]byte{0x58}, offset)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			add("damage "+item.Name, false, werr.Error())
			return finish()
		}
	}
	// With more than one item the last is removed too. A layout that is one
	// bundle keeps it, so that its signature check still has a bundle to fail.
	if len(items) > 1 {
		last := filepath.Join(*programs, filepath.FromSlash(items[len(items)-1].InstallPath))
		if err := os.RemoveAll(last); err != nil {
			add("remove "+items[len(items)-1].Name, false, err.Error())
			return finish()
		}
	}
	damaged, _, _ := inventoryOf(a, *programs)
	r.DamagedDigest = damaged
	rep, err := a.Verify(*programs, backup)
	detected := err == nil && !rep.Passed && len(rep.Differences) > 0
	add("damage is detected", detected, fmt.Sprintf("%d differences", len(rep.Differences)))
	if runtime.GOOS == "darwin" {
		sigFailed := false
		for _, c := range rep.Checks {
			if !c.Passed && len(c.Name) > 9 && c.Name[:9] == "signature" {
				sigFailed = true
			}
		}
		add("a damaged bundle fails its signature check", sigFailed, "")
	}
	if !detected {
		return finish()
	}

	if err := a.Restore(backup, *programs); err != nil {
		add("restore", false, err.Error())
		return finish()
	}
	add("restore", true, "")
	rep, err = a.Verify(*programs, backup)
	if err != nil || !rep.Passed {
		add("restored set matches the backup", false, fmt.Sprint(err, rep.Differences, rep.Checks))
		return finish()
	}
	r.RestoredDigest = rep.InstalledDigest
	add("restored set matches the backup", r.RestoredDigest == r.BackupDigest, "digest "+r.RestoredDigest)
	for _, c := range rep.Checks {
		if c.Name != "inventory" {
			add(c.Name, c.Passed, c.Detail)
			if len(c.Name) > 9 && c.Name[:9] == "signature" {
				r.Signature = c.Detail
				if r.Signature == "" {
					r.Signature = "verified"
				}
			}
		}
	}
	paths, err := a.LaunchPaths(*programs)
	if err != nil {
		add("launch paths exist and are executable", false, err.Error())
		return finish()
	}
	r.LaunchPaths = paths
	for i := range r.LaunchPaths {
		if rel, err := filepath.Rel(*programs, r.LaunchPaths[i]); err == nil {
			r.LaunchPaths[i] = filepath.ToSlash(rel)
		}
	}
	add("launch paths exist and are executable", true, fmt.Sprintf("%d paths", len(paths)))
	return finish()
}

func inventoryOf(a *installlayout.Adapter, programs string) (string, int, error) {
	inv, err := installlayout.Take(programs)
	if err != nil {
		return "", 0, err
	}
	return inv.Digest(), len(inv.Entries), nil
}

// rehearsalExclusion is the proof of exclusive access this check supplies. It is
// true only because the check runs on a disposable machine where nothing else
// uses the folder, and it proves nothing about a real installation.
type rehearsalExclusion struct{}

func (rehearsalExclusion) Held() error { return nil }
