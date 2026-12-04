//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"studio/internal/hostintegration"
)

// Elsewhere than Windows the ordinary installation writes no PATH entry and no
// window shortcut. On Linux it writes the document application's desktop entry
// into the person's applications folder, and on macOS it registers nothing. The
// scope watches the applications folder, so the check measures that one write
// on Linux and shows that nothing was written on macOS.

func applicationsFolder() (string, error) {
	if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
		return filepath.Join(data, "applications"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Applications"), nil
	}
	return filepath.Join(home, ".local", "share", "applications"), nil
}

func scopes(h *hostintegration.Host) error {
	dir, err := applicationsFolder()
	if err != nil {
		return err
	}
	return h.AddFolder("apps", dir)
}

// seed puts an unrelated desktop entry in place that the installer must not touch.
func seed(h *hostintegration.Host, work string) ([]hostintegration.Entry, error) {
	e := hostintegration.Entry{ID: hostintegration.ID{Scope: "apps", Kind: hostintegration.KindFile, Path: "rehearsal-unrelated.desktop"}, Data: []byte("[Desktop Entry]\nType=Application\nName=Unrelated\nExec=true\n")}
	return []hostintegration.Entry{e}, h.Put(e)
}

func laterChanges(h *hostintegration.Host) ([]hostintegration.ID, error) {
	e := hostintegration.Entry{ID: hostintegration.ID{Scope: "apps", Kind: hostintegration.KindFile, Path: "rehearsal-later.desktop"}, Data: []byte("[Desktop Entry]\nType=Application\nName=Later\nExec=true\n")}
	return []hostintegration.ID{e.ID}, h.Put(e)
}

// expectations asserts what the installer's code says it writes on this system.
func expectations(changes []hostintegration.Change, seeded []hostintegration.Entry) []expectation {
	var desktop int
	for _, c := range changes {
		if c.ID.Scope == "apps" && c.Op == hostintegration.OpAdd && strings.HasSuffix(c.ID.Path, ".desktop") {
			desktop++
		}
	}
	var out []expectation
	switch runtime.GOOS {
	case "linux":
		out = append(out, expectation{"one desktop entry was added for the document application", desktop == 1, fmt.Sprintf("%d added", desktop)})
	default:
		out = append(out, expectation{"nothing was registered on this system", len(changes) == 0, fmt.Sprintf("%d writes observed", len(changes))})
	}
	for _, s := range seeded {
		s := s
		touched := false
		for _, c := range changes {
			if c.ID == s.ID {
				touched = true
			}
		}
		out = append(out, expectation{"the installer did not touch the unrelated entry " + s.ID.String(), !touched, ""})
	}
	return out
}

// expectedInstall is exit code 1 on every system but Windows. The last step of
// the installation puts the program folder on the person's PATH, which is built
// only for Windows, so on other systems it returns an error that the step
// counts as a failure, and the installation reports itself unfinished although
// its other steps ran. This is recorded as a finding in the mutation-path
// review and asserted here so that a fix is noticed.
func expectedInstall() installExpectation {
	return installExpectation{code: 1, logContains: "could not be put on your PATH", why: "putting the programs on the PATH is not built for this system"}
}
