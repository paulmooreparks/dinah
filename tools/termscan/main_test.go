package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"studio/internal/termscanpolicy"
	"testing"
)

func TestTermscanReportsOnlyHashAndListLine(t *testing.T) {
	dir := t.TempDir()
	list := filepath.Join(dir, "terms.txt")
	if err := os.WriteFile(list, []byte("# comment\n\nsecretword\nfoo[0-9]+\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	terms, err := readTerms(list)
	if err != nil {
		t.Fatal(err)
	}
	in := "0123456789abcdef\tA clean message\x00" +
		"fedcba9876543210\tMentions SecretWord here\x00" +
		"patch\t+ a line with foo42 in it\x00"
	var out strings.Builder
	hits, records := scan(in, terms, &out)
	if records != 3 || hits != 2 {
		t.Fatalf("records %d hits %d, want 3 and 2", records, hits)
	}
	got := out.String()
	if !strings.Contains(got, "fedcba98 list line 3") || !strings.Contains(got, "patch list line 4") {
		t.Fatalf("unexpected report:\n%s", got)
	}
	if strings.Contains(strings.ToLower(got), "secretword") || strings.Contains(got, "foo42") {
		t.Fatalf("the report must not repeat the matched text:\n%s", got)
	}
}

func TestTermscanRefusesABadPattern(t *testing.T) {
	list := filepath.Join(t.TempDir(), "terms.txt")
	if err := os.WriteFile(list, []byte("ok\n(unclosed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readTerms(list); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("want an error naming line 2, got %v", err)
	}
}

func TestPatchExemptionsKeepOrdinarySourceAndMessagesScanned(t *testing.T) {
	terms := []term{{line: 1, re: regexp.MustCompile("secretword")}}
	patch := func(old, next string) string {
		return "diff --git a/" + old + " b/" + next + "\n--- a/" + old + "\n+++ b/" + next + "\n@@ -1 +1 @@\n+secretword\n"
	}
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"vendor", patch("vendor/lib.js", "vendor/lib.js"), 0},
		{"nested vendor", patch("app/vendor/lib.js", "app/vendor/lib.js"), 0},
		{"minified", patch("app.min.js", "app.min.js"), 0},
		{"ordinary source", patch("app/source.js", "app/source.js"), 1},
		{"similar directory", patch("app/vendorish/lib.js", "app/vendorish/lib.js"), 1},
		{"rename out", patch("vendor/lib.js", "app/lib.js"), 1},
		{"mixed", patch("vendor/lib.js", "vendor/lib.js") + patch("app.js", "app.js"), 1},
		{"unknown format", "+secretword", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			hits, _ := scan("patch\t"+tc.body+"\x00", terms, &out)
			if hits != tc.want {
				t.Fatalf("hits %d, want %d", hits, tc.want)
			}
		})
	}
	var out strings.Builder
	hits, _ := scan("0123456789\t"+patch("vendor/lib.js", "vendor/lib.js")+"\x00", terms, &out)
	if hits != 1 {
		t.Fatal("commit message was exempted")
	}
}

func TestSharedExemptSet(t *testing.T) {
	terms := []term{{line: 1, re: regexp.MustCompile("quillfeather")}}
	for _, path := range []string{"vendor/lib.js", "app/vendor/lib.js", "app.min.js", "app/source.js", "vendorish/lib.js", "app.min.css", "Vendor/lib.js", "app.js"} {
		t.Run(path, func(t *testing.T) {
			body := fmt.Sprintf("patch\tdiff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n@@ -0,0 +1 @@\n+quillfeather\n\x00", path, path, path, path)
			var out strings.Builder
			hits, _ := scan(body, terms, &out)
			if (hits == 0) != termscanpolicy.Exempt(path) {
				t.Fatalf("scanner disagrees with shared path policy for %s", path)
			}
		})
	}
}

// mapTerms are the words a source map test hides in its fields: an invented
// one always, and every term of the private list that is plain letters and
// digits when DINAH_FORBIDDEN_TERMS names the list, read at test time as the
// guard reads it, so no real term is written here. Each is matched by a
// pattern of its own, and none is ever printed.
func mapTerms(t *testing.T) ([]string, []term) {
	t.Helper()
	words := []string{"quillfeather"}
	if path := os.Getenv("DINAH_FORBIDDEN_TERMS"); path != "" {
		listed, err := readTerms(path)
		if err != nil {
			t.Fatal(err)
		}
		plain := regexp.MustCompile(`^\(\?i\)[A-Za-z0-9]+$`)
		for _, tm := range listed {
			if source := tm.re.String(); plain.MatchString(source) {
				words = append(words, strings.TrimPrefix(source, "(?i)"))
			}
		}
	}
	var terms []term
	for i, w := range words {
		terms = append(terms, term{line: i + 1, re: regexp.MustCompile("(?i)" + regexp.QuoteMeta(w))})
	}
	return words, terms
}

// mapPatch is a patch adding a generated source map, as a release commit has.
func mapPatch(sourceMap string) string {
	return "patch\tdiff --git a/dist/min/app.css.map b/dist/min/app.css.map\nnew file mode 100644\n--- /dev/null\n+++ b/dist/min/app.css.map\n@@ -0,0 +1 @@\n+" + sourceMap + "\n\\ No newline at end of file\n\x00"
}

// A version-3 source map whose "mappings" field is only the base64 VLQ
// alphabet is not matched there, since that field encodes numbers. PUDL's
// release candidate e9e3bf59 was held on 8 December 2026 by a match inside
// the mappings of its generated dist/min/pudl.css.map.
func TestASourceMapsEncodedMappingsAreNotReadAsWords(t *testing.T) {
	words, terms := mapTerms(t)
	for i, w := range words {
		sourceMap := `{"version":3,"file":"app.min.css","sources":["app.css"],"names":[],"mappings":"AAAA,CAAC;` + w + `,EAAE"}`
		var out strings.Builder
		if hits, _ := scan(mapPatch(sourceMap), terms, &out); hits != 0 {
			t.Fatalf("term %d inside a source map's encoded mappings stopped the scan", i+1)
		}
		lines := strings.Split(termscanpolicy.WithoutSourceMapMappings("{\n"+sourceMap[1:]), "\n")
		if len(lines) != 2 {
			t.Fatalf("emptying the mappings changed the map's lines")
		}
	}
}

// Every other field of a source map is still read in full, and a map that
// does not parse, is not version 3, or has anything outside the VLQ alphabet
// in its mappings is read whole.
func TestASourceMapsOtherFieldsAreStillRead(t *testing.T) {
	words, terms := mapTerms(t)
	for i, w := range words {
		for _, sourceMap := range []string{
			`{"version":3,"file":"app.min.css","sources":["app.css"],"names":["` + w + `"],"mappings":"AAAA"}`,
			`{"version":3,"sources":["` + w + `.css"],"names":[],"mappings":"AAAA"}`,
			`{"version":3,"sources":[],"names":[],"sourcesContent":["a ` + w + ` b"],"mappings":"AAAA"}`,
			`{"version":3,"sources":[],"names":[],"mappings":"AAAA","x_extra":"` + w + `"}`,
			`{"version":3,"sources":[],"names":[],"mappings":"AAAA ` + w + `"}`,
			`{"version":2,"sources":[],"names":[],"mappings":"AAAA` + w + `"}`,
			`{"version":3,"sources":[],"names":[],"mappings":"AAAA` + w + `"`,
			`{"version":3,"mappings":"AAAA","mappings":"` + w + `"}`,
		} {
			var out strings.Builder
			if hits, _ := scan(mapPatch(sourceMap), terms, &out); hits != 1 {
				t.Fatalf("term %d outside a source map's encoded mappings was not found (%d hits)", i+1, hits)
			}
		}
	}
}
