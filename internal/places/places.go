// Package places is where the program works out the folders it uses that
// belong to the person or to the system: the product's state folder, its
// program folder, the person's own folder and configuration folder, and the
// folders that Windows keeps under the person's profile. Everything else asks
// here, so that a rule about where a program may read or write has one place
// to stand. A test in this repository fails when other code reads these
// folders itself (scan_test.go).
//
// Each function returns what the body it replaced returned, error included.
package places

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"studio/internal/profile"
)

// UserHome is the person's own folder.
func UserHome() (string, error) {
	if dir, ok := redirected("home"); ok {
		return dir, nil
	}
	return place(os.UserHomeDir())
}

// UserConfig is the person's folder for the applications' configuration.
func UserConfig() (string, error) {
	if dir, ok := redirected("config"); ok {
		return dir, nil
	}
	return place(os.UserConfigDir())
}

// StateHome is the folder where the product p keeps its state: the profile's
// home variable (DINAH_HOME) when it is set, otherwise the profile's home
// folder (.dinah) in the person's own folder.
func StateHome(p profile.Profile) (string, error) {
	if h := os.Getenv(p.HomeVar()); h != "" {
		return place(h, nil)
	}
	u, err := UserHome()
	if err != nil {
		return place("", err)
	}
	return place(filepath.Join(u, p.HomeFolder), nil)
}

// ProgramFolderVar is the environment variable that sets the program folder
// of the product p in place of the usual one, such as DINAH_PROGRAMS.
func ProgramFolderVar(p profile.Profile) string { return p.EnvPrefix + "PROGRAMS" }

// ProgramFolder is the program folder of the product p: the folder its
// variable sets, or the product's name in the person's own program folder.
func ProgramFolder(p profile.Profile) (string, error) {
	if set := strings.TrimSpace(os.Getenv(ProgramFolderVar(p))); set != "" {
		if !filepath.IsAbs(set) {
			return place("", errors.New(ProgramFolderVar(p)+" must be a full path"))
		}
		return place(filepath.Clean(set), nil)
	}
	if p.Name == "" || strings.ContainsAny(p.Name, `\/:*?"<>|`) {
		return place("", errors.New("the product's name cannot be a folder's name"))
	}
	root, err := userProgramFolder()
	if err != nil {
		return place("", err)
	}
	return place(filepath.Join(root, p.Name), nil)
}

// AppData is the folder Windows gives in APPDATA, or "" when it is not set.
func AppData() string { return placeString(os.Getenv("APPDATA"), "appdata") }

// LocalAppData is the folder Windows gives in LOCALAPPDATA, or "" when it is
// not set.
func LocalAppData() string { return placeString(os.Getenv("LOCALAPPDATA"), "local") }

// XDGDataHome is the folder XDG_DATA_HOME sets, or "" when it is not set.
func XDGDataHome() string { return placeString(os.Getenv("XDG_DATA_HOME"), "xdg-data") }

// ProgramFiles is the folder Windows gives in ProgramFiles, or "" when it is
// not set. It is the machine's, which a test cannot write to without
// elevation, and its only callers look for the system's own programs (node and
// the shells), so the guard does not refuse it.
func ProgramFiles() string { return os.Getenv("ProgramFiles") }
