//go:build !windows

package places

// longPath is p: only Windows has short names.
func longPath(p string) string { return p }
