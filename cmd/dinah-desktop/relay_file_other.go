//go:build !windows

package main

import "os"

// createOwnerOnly creates a new file in dir with mode 0600, so only the owner
// can open it, set when the file is created. pattern holds one "*", which
// os.CreateTemp replaces with a random string.
func createOwnerOnly(dir, pattern string) (*os.File, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		name := f.Name()
		f.Close()
		_ = os.Remove(name)
		return nil, err
	}
	return f, nil
}
