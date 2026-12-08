// Command termscan checks unpublished commits against the private
// forbidden-terms list, which the tracked-files guard in internal/profile
// cannot do: that guard reads only the files in the tree, so a term in a
// commit message, or in a commit whose file was changed again before the
// push, would reach the public history unseen.
//
// It reads records from standard input, separated by NUL bytes, each one
// "<commit hash><TAB><text>", and matches every record's text against each
// pattern in the list (Go regular expressions, matched without regard to
// case; blank lines and lines starting with # are skipped). It prints only
// the short hash and the list's line number for a match, never the matched
// text, since the list itself is private. It exits 1 when anything matched
// and 2 on a usage or reading error.
//
// Run from the repository root before pushing master:
//
//	{ git log -z --format='%H%x09%B' origin/master..HEAD; printf 'patch\t'; git diff origin/master..HEAD; printf '\0'; } \
//	  | go run ./tools/termscan ~/.dinah/forbidden-terms.txt
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"studio/internal/termscanpolicy"
)

type term struct {
	line int
	re   *regexp.Regexp
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: termscan <terms file> < records")
		os.Exit(2)
	}
	terms, err := readTerms(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "termscan:", err)
		os.Exit(2)
	}
	if len(terms) == 0 {
		fmt.Fprintln(os.Stderr, "termscan: the terms file has no patterns")
		os.Exit(2)
	}
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "termscan:", err)
		os.Exit(2)
	}
	hits, records := scan(string(in), terms, os.Stdout)
	fmt.Println("records scanned:", records, "hits:", hits)
	if hits > 0 {
		os.Exit(1)
	}
}

func readTerms(path string) ([]term, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var terms []term
	s := bufio.NewScanner(f)
	for n := 1; s.Scan(); n++ {
		l := strings.TrimSpace(s.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		re, err := regexp.Compile("(?i)" + l)
		if err != nil {
			return nil, fmt.Errorf("line %d of the terms file is not a valid pattern", n)
		}
		terms = append(terms, term{n, re})
	}
	return terms, s.Err()
}

func scan(in string, terms []term, out io.Writer) (hits, records int) {
	for _, rec := range strings.Split(in, "\x00") {
		hash, body, ok := strings.Cut(strings.TrimSpace(rec), "\t")
		if !ok {
			continue
		}
		records++
		if hash == "patch" {
			body = nonExemptPatch(body)
		}
		if len(hash) > 8 {
			hash = hash[:8]
		}
		for _, t := range terms {
			if t.re.MatchString(body) {
				fmt.Fprintln(out, hash, "list line", t.line)
				hits++
			}
		}
	}
	return hits, records
}

// Only complete file patches with exempt old and new paths are omitted.
// Commit messages and unrecognized patch formats remain scanned.
func nonExemptPatch(body string) string {
	var kept strings.Builder
	parts := strings.Split("\n"+body, "\ndiff --git ")
	kept.WriteString(parts[0])
	for _, part := range parts[1:] {
		old, next := "", ""
		for _, line := range strings.Split(part, "\n") {
			if strings.HasPrefix(line, "@@") {
				break
			}
			if strings.HasPrefix(line, "--- ") {
				old = patchPath(line[4:])
			}
			if strings.HasPrefix(line, "+++ ") {
				next = patchPath(line[4:])
			}
		}
		if old != "" && next != "" && exemptPatchPath(old) && exemptPatchPath(next) && (old != "/dev/null" || next != "/dev/null") {
			continue
		}
		kept.WriteString("\ndiff --git ")
		kept.WriteString(withoutMapMappings(part))
	}
	return kept.String()
}

func patchPath(path string) string {
	if strings.HasPrefix(path, "\"") {
		decoded, err := strconv.Unquote(path)
		if err != nil {
			return ""
		}
		path = decoded
	}
	if path == "/dev/null" {
		return path
	}
	if !strings.HasPrefix(path, "a/") && !strings.HasPrefix(path, "b/") {
		return ""
	}
	return path[2:]
}

func exemptPatchPath(path string) bool {
	return path == "/dev/null" || termscanpolicy.Exempt(path)
}

// withoutMapMappings empties the "mappings" field of a source map that a
// file patch adds or removes whole, under termscanpolicy's rule, so the
// numbers it encodes are not read as words. The added lines and the removed
// lines are each read as one text; anything that is not a source map under
// that rule, or a map only partly in the patch, is left to be scanned whole.
func withoutMapMappings(part string) string {
	lines := strings.Split(part, "\n")
	for _, sign := range []string{"+", "-"} {
		var at []int
		var content []string
		hunk := false
		for i, line := range lines {
			if strings.HasPrefix(line, "@@") {
				hunk = true
				continue
			}
			if hunk && strings.HasPrefix(line, sign) {
				at = append(at, i)
				content = append(content, line[1:])
			}
		}
		text := strings.Join(content, "\n")
		kept := termscanpolicy.WithoutSourceMapMappings(text)
		if kept == text {
			continue
		}
		out := strings.Split(kept, "\n")
		if len(out) != len(at) {
			continue
		}
		for k, i := range at {
			lines[i] = sign + out[k]
		}
	}
	return strings.Join(lines, "\n")
}
