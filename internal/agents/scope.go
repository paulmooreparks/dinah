package agents

import (
	"path/filepath"

	"studio/internal/layout"
)

// Scope limits where the programs of the agent providers are looked for. A nil
// *Scope means no limit, which is the usual search. A non-nil Scope means
// "look only here": the search reads its Folders and nothing else, and a
// Scope with no folders finds nothing and starts nothing. It never falls back
// to the usual search. A caller passes the scope to each search, so that
// searches running at the same time share no state (docs/design/provider-discovery-scope.md).
type Scope struct {
	// Folders are the folders to search. A folder that is not absolute is
	// ignored.
	Folders []string
}

// Contains says whether a program lies inside one of the scope's folders,
// following links on both sides. A nil scope contains every path.
func (s *Scope) Contains(path string) bool {
	if s == nil {
		return true
	}
	resolved, err := ResolvePath(path)
	if err != nil {
		return false
	}
	for _, folder := range s.Folders {
		if !filepath.IsAbs(folder) {
			continue
		}
		if real, err := ResolvePath(folder); err == nil && layout.Inside(real, resolved) {
			return true
		}
	}
	return false
}
