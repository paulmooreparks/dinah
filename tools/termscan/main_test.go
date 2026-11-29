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
