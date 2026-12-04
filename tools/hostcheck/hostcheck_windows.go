//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"studio/internal/hostintegration"
	"studio/internal/profile"
	"studio/internal/programs"
)

// On Windows the ordinary installation writes the user's PATH under
// HKEY_CURRENT_USER\Environment, the registrations of the stand-alone document
// application under HKEY_CURRENT_USER\Software\Classes, and shortcuts in the
// person's Start menu programs, and it retargets other shortcuts there that
// start the program an earlier installation put in the home folder's bin. The
// three scopes watch those three places. The check measures the writes and
// does not take this list on trust: it asserts that the writes it reads about
// in the installer's code are present, and reports every other write it sees.

func startMenuPrograms() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`)
}

func scopes(h *hostintegration.Host) error {
	if err := h.AddRegistry("env", `Environment`); err != nil {
		return err
	}
	if err := h.AddRegistry("classes", `Software\Classes`); err != nil {
		return err
	}
	return h.AddFolder("menu", startMenuPrograms())
}

// utf16Empty is an empty REG_SZ value as the registry stores it.
var utf16Empty = []byte{0, 0}

// seed puts entries in place that the installer must leave alone, and a real
// shortcut to the earlier window program location, which it retargets.
func seed(h *hostintegration.Host, work string) ([]hostintegration.Entry, error) {
	var unrelated []hostintegration.Entry
	put := func(e hostintegration.Entry) error {
		if err := h.Put(e); err != nil {
			return err
		}
		unrelated = append(unrelated, e)
		return nil
	}
	if err := h.Put(hostintegration.Entry{ID: hostintegration.ID{Scope: "classes", Kind: hostintegration.KindKey, Path: `.md\OpenWithProgids`}}); err != nil {
		return nil, err
	}
	if err := put(hostintegration.Entry{ID: hostintegration.ID{Scope: "classes", Kind: hostintegration.KindValue, Path: `.md\OpenWithProgids`, Name: "Rehearsal.Unrelated"}, Type: 1, Data: utf16Empty}); err != nil {
		return nil, err
	}
	if err := put(hostintegration.Entry{ID: hostintegration.ID{Scope: "classes", Kind: hostintegration.KindValue, Path: `Applications\rehearsal-unrelated.exe`, Name: "FriendlyAppName"}, Type: 1, Data: []byte("U\x00n\x00r\x00\x00\x00")}); err != nil {
		return nil, err
	}
	if err := put(hostintegration.Entry{ID: hostintegration.ID{Scope: "menu", Kind: hostintegration.KindFile, Path: "Unrelated.lnk"}, Data: []byte("an unrelated shortcut")}); err != nil {
		return nil, err
	}
	// A real shortcut to the window program in the home folder's bin, which the
	// installer's retargeting must rewrite to the program folder and a rollback
	// must put back. The shortcut is made with the Windows Script Host, as the
	// installer makes its own.
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	prof := profile.Current()
	earlier := filepath.Join(home, prof.HomeFolder, "bin", programs.FileName(prof.WindowProgram))
	link := filepath.Join(startMenuPrograms(), "Rehearsal Person Shortcut.lnk")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return nil, err
	}
	script := fmt.Sprintf(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s'); $s.TargetPath='%s'; $s.Save()`, strings.ReplaceAll(link, "'", "''"), strings.ReplaceAll(earlier, "'", "''"))
	if out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("making the person's shortcut: %w: %s", err, out)
	}
	return unrelated, nil
}

// laterChanges makes changes of the person's after the installation: a new
// shortcut and a new registration value in a key the installation also used.
// A rollback must keep both.
func laterChanges(h *hostintegration.Host) ([]hostintegration.ID, error) {
	later := []hostintegration.Entry{
		{ID: hostintegration.ID{Scope: "menu", Kind: hostintegration.KindFile, Path: "Later.lnk"}, Data: []byte("added after the installation")},
		{ID: hostintegration.ID{Scope: "classes", Kind: hostintegration.KindValue, Path: `.md\OpenWithProgids`, Name: "Rehearsal.Later"}, Type: 1, Data: utf16Empty},
	}
	var ids []hostintegration.ID
	for _, e := range later {
		if err := h.Put(e); err != nil {
			return nil, err
		}
		ids = append(ids, e.ID)
	}
	return ids, nil
}

// expectations asserts the writes the installer's code describes, against the
// writes that were measured. A missing expected write is a failure, and so is
// a write to a seeded entry, which the installer must not make.
func expectations(changes []hostintegration.Change, seeded []hostintegration.Entry) []expectation {
	has := func(match func(hostintegration.Change) bool) bool {
		for _, c := range changes {
			if match(c) {
				return true
			}
		}
		return false
	}
	var out []expectation
	out = append(out, expectation{"the user PATH was changed", has(func(c hostintegration.Change) bool {
		return c.ID.Scope == "env" && c.ID.Kind == hostintegration.KindValue && c.ID.Name == "Path" && c.ID.Path == ""
	}), "HKEY_CURRENT_USER\\Environment\\Path"})
	out = append(out, expectation{"the document application's program was registered", has(func(c hostintegration.Change) bool {
		return c.Op == hostintegration.OpAdd && c.ID.Scope == "classes" && c.ID.Name == "FriendlyAppName" && strings.HasPrefix(c.ID.Path, `Applications\`) && c.ID.Path != `Applications\rehearsal-unrelated.exe`
	}), "Software\\Classes\\Applications\\<program>"})
	out = append(out, expectation{"the document application's ProgID was registered", has(func(c hostintegration.Change) bool {
		return c.Op == hostintegration.OpAdd && c.ID.Scope == "classes" && c.ID.Kind == hostintegration.KindKey && strings.HasSuffix(c.ID.Path, ".Document")
	}), "Software\\Classes\\<product>.<application>.Document"})
	for _, ext := range []string{".md", ".markdown", ".txt"} {
		ext := ext
		out = append(out, expectation{"the application is offered in Open With for " + ext, has(func(c hostintegration.Change) bool {
			return c.Op == hostintegration.OpAdd && c.ID.Scope == "classes" && c.ID.Kind == hostintegration.KindValue && c.ID.Path == ext+`\OpenWithProgids` && strings.HasSuffix(c.ID.Name, ".Document")
		}), ""})
	}
	added := 0
	for _, c := range changes {
		if c.Op == hostintegration.OpAdd && c.ID.Scope == "menu" && strings.HasSuffix(c.ID.Path, ".lnk") {
			added++
		}
	}
	out = append(out, expectation{"two Start menu shortcuts were added, one for the window and one for the editor", added == 2, fmt.Sprintf("%d added", added)})
	out = append(out, expectation{"the person's shortcut to the earlier program was retargeted", has(func(c hostintegration.Change) bool {
		return c.Op == hostintegration.OpModify && c.ID.Scope == "menu" && c.ID.Path == "Rehearsal Person Shortcut.lnk"
	}), ""})
	for _, s := range seeded {
		s := s
		out = append(out, expectation{"the installer did not touch the unrelated entry " + s.ID.String(), !has(func(c hostintegration.Change) bool { return c.ID == s.ID }), ""})
	}
	return out
}

// expectedInstall is exit code 0: every step of the installation exists on
// Windows.
func expectedInstall() installExpectation { return installExpectation{} }
