// Package termscanpolicy defines path exemptions shared by private-term checks.
package termscanpolicy

import (
	"path/filepath"
	"strings"
)

// Exempt reports whether a repository-relative path is vendored or minified JavaScript.
func Exempt(path string) bool {
	path = filepath.ToSlash(path)
	return strings.HasPrefix(path, "vendor/") || strings.Contains(path, "/vendor/") || strings.HasSuffix(path, ".min.js")
}
