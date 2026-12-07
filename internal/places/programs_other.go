//go:build !windows

package places

import "path/filepath"

// userProgramFolder is the person's own folder for programs elsewhere than
// Windows: the XDG data folder's programs, which is ~/.local/share/programs
// when XDG_DATA_HOME is not set.
// https://specifications.freedesktop.org/basedir-spec/latest/
func userProgramFolder() (string, error) {
	if data := XDGDataHome(); filepath.IsAbs(data) {
		return place(filepath.Join(data, "programs"), nil)
	}
	home, err := UserHome()
	if err != nil {
		return place("", err)
	}
	return place(filepath.Join(home, ".local", "share", "programs"), nil)
}
