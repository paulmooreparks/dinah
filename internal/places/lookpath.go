package places

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// LookPath is exec.LookPath for the programs of the person's agents. While the
// guard is active it looks only in the search path's entries that are inside
// the root, so that a program of the person's own is never found. A shell, or
// any program the system provides, keeps exec.LookPath.
func LookPath(name string) (string, error) {
	if _, active := TestRoot(); !active {
		return exec.LookPath(name)
	}
	if strings.ContainsAny(name, `/\`) {
		found, err := exec.LookPath(name)
		return place(found, err)
	}
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = strings.Split(strings.ToLower(os.Getenv("PATHEXT")), ";")
		if len(exts) == 1 && exts[0] == "" {
			exts = []string{".com", ".exe", ".bat", ".cmd"}
		}
	}
	for _, dir := range filepath.SplitList(SearchPath()) {
		for _, ext := range exts {
			candidate := filepath.Join(dir, name+ext)
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode()&0o111 != 0) {
				return candidate, nil
			}
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}
