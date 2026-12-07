// Package agents reaches the agents Dinah works with, Devin through
// `devin acp` and Codex through its app server, for the programs that run
// agent steps: finding their executables, opening sessions, sending prompts,
// choosing models and answering the agents' own requests, which are to read
// and write files and to ask the person's permission. The protocols are
// packages acp and codexagent; this package is what a host does with them.
package agents

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"studio/internal/layout"
	"studio/internal/places"
)

// FindExecutable finds an agent's executable on the search path, and in its
// usual install folder on Windows. It never runs a candidate or searches the
// current folder, and it skips any candidate inside one of the workspaces,
// following links, so that a workspace cannot supply the agent that works
// in it.
//
// Devin is found by FindDevin, which also checks that what it finds is the
// Devin command line.
func FindExecutable(name string, workspaces []string) string {
	return FindExecutableScoped(name, workspaces, nil)
}

// FindExecutableScoped is FindExecutable limited by a scope. A non-nil scope
// replaces the whole search: only its folders are listed, and neither the
// process's search path, the account's current one, the install folders nor
// the registry is consulted.
func FindExecutableScoped(name string, workspaces []string, scope *Scope) string {
	if name == "devin" {
		path, _ := FindDevinScoped(workspaces, scope)
		return path
	}
	if all := executablesFor(name, workspaces, scope); len(all) > 0 {
		return all[0]
	}
	return ""
}

// executablesFor lists the executables of a name under a scope, or under the
// usual search when the scope is nil. The usual search path is read only then.
func executablesFor(name string, workspaces []string, scope *Scope) []string {
	if scope != nil {
		return executablesInDirs(name, workspaces, scope.Folders, false)
	}
	return executablesIn(name, workspaces, searchPath())
}

// installedPathOf is the account's current search path; a test replaces it to see
// whether a search read it.
var installedPathOf = func() string {
	// The account's search path is the person's own, which no variable
	// redirects, so a guarded process does not read it.
	if places.AccountState("the account's search path") != nil {
		return ""
	}
	return installedPath()
}

// searchPath is the search path, with the one the person's account has now
// added, since the app's own may predate an install.
func searchPath() string {
	path := places.SearchPath()
	if current := installedPathOf(); current != "" {
		path += string(os.PathListSeparator) + current
	}
	return path
}

func findExecutableIn(name string, workspaces []string, searchPath string) string {
	if all := executablesIn(name, workspaces, searchPath); len(all) > 0 {
		return all[0]
	}
	return ""
}

// executablesIn lists every executable of the name on the search path, and in
// its usual install folder on Windows, in search order and each once, leaving
// out those inside a workspace.
func executablesIn(name string, workspaces []string, searchPath string) []string {
	return executablesInDirs(name, workspaces, filepath.SplitList(searchPath), true)
}

// executablesInDirs is executablesIn over a list of folders. The install
// folders on Windows are added only when installFolders is true. A folder
// that is not absolute is skipped.
func executablesInDirs(name string, workspaces []string, dirs []string, installFolders bool) []string {
	var found []string
	seen := map[string]bool{}
	var candidates []string
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, ext := range []string{"", ".exe", ".cmd"} {
			candidates = append(candidates, filepath.Join(dir, name+ext))
		}
	}
	if installFolders && runtime.GOOS == "windows" {
		switch name {
		case "devin":
			candidates = append(candidates, filepath.Join(places.LocalAppData(), "devin", "cli", "bin", "devin.exe"))
		case "ollama":
			candidates = append(candidates, filepath.Join(places.LocalAppData(), "Programs", "Ollama", "ollama.exe"))
		case "claude":
			candidates = append(candidates, filepath.Join(places.AppData(), "npm", "claude.cmd"))
		case "node":
			// Node.js's Windows installer puts it here as well as on the
			// search path; Claude's adapter runs on it.
			candidates = append(candidates, filepath.Join(places.ProgramFiles(), "nodejs", "node.exe"))
		case "codex":
			candidates = append(candidates, filepath.Join(places.AppData(), "npm", "codex.cmd"))
		case "agy":
			// Antigravity's install script puts its command line here and
			// leaves the folder off the search path of running programs.
			candidates = append(candidates, filepath.Join(places.LocalAppData(), "agy", "bin", "agy.exe"))
		}
	}
	for _, candidate := range candidates {
		if !filepath.IsAbs(candidate) {
			continue
		}
		if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(candidate), ".exe") && !strings.EqualFold(filepath.Ext(candidate), ".cmd") {
			continue
		}
		resolved, err := ResolvePath(candidate)
		if err != nil {
			continue
		}
		blocked := false
		for _, ws := range workspaces {
			if ws == "" {
				continue
			}
			if layout.Inside(ws, candidate) || layout.SamePath(ws, candidate) {
				blocked = true
				break
			}
			if real, err := ResolvePath(ws); err == nil && (layout.Inside(real, resolved) || layout.SamePath(real, resolved)) {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		if st, err := os.Stat(resolved); err == nil && !st.IsDir() {
			if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
				continue
			}
			key := strings.ToLower(resolved)
			if runtime.GOOS != "windows" {
				key = resolved
			}
			if !seen[key] {
				seen[key] = true
				found = append(found, resolved)
			}
		}
	}
	return found
}

// CheckExecutable checks an executable the person chose for an agent and
// returns it with its links resolved. It never runs it.
func CheckExecutable(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("choose an absolute executable path")
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".exe" && ext != ".cmd" && ext != ".bat" {
			return "", errors.New("choose an .exe, .cmd or .bat file")
		}
	}
	resolved, err := ResolvePath(path)
	if err != nil {
		return "", fmt.Errorf("cannot access the selected executable: %w", err)
	}
	info, err := os.Stat(resolved)
	if err == nil && info.IsDir() && strings.EqualFold(filepath.Ext(resolved), ".app") {
		return "", errors.New("the selected item is an application package; choose the agent's command line inside it, or install the command line and use automatic discovery")
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("the selected path is not an executable file")
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		return "", errors.New("the selected file is not executable")
	}
	return resolved, nil
}
