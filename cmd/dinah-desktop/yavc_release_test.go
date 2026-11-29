package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var yavcPudlPin = regexp.MustCompile(`(?m)^\| PUDL \| ([0-9]+\.[0-9]+\.[0-9]+)[, |]`)
var pudlReleaseNumber = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func yavcPudlExact(host, bundled string) (bool, error) {
	if !pudlReleaseNumber.MatchString(host) || !pudlReleaseNumber.MatchString(bundled) {
		return false, fmt.Errorf("invalid PUDL release: host %q, bundled %q", host, bundled)
	}
	if strings.Join(strings.Split(host, ".")[:2], ".") != strings.Join(strings.Split(bundled, ".")[:2], ".") {
		return false, fmt.Errorf("PUDL major/minor releases differ: host %s, bundled %s", host, bundled)
	}
	return host == bundled, nil
}

func TestYavcPudlPatchCompatibility(t *testing.T) {
	for _, tc := range []struct {
		host, bundled  string
		exact, allowed bool
	}{
		{"0.112.0", "0.112.0", true, true},
		{"0.112.1", "0.112.0", false, true},
		{"0.112.0", "0.112.1", false, true},
		{"0.113.0", "0.112.0", false, false},
		{"1.112.0", "0.112.0", false, false},
		{"", "0.112.0", false, false},
		{"0.112.1-preview", "0.112.0", false, false},
		{"0.112.0", "0.112", false, false},
	} {
		t.Run(tc.host+"/"+tc.bundled, func(t *testing.T) {
			exact, err := yavcPudlExact(tc.host, tc.bundled)
			if (err == nil) != tc.allowed || exact != tc.exact {
				t.Fatalf("exact=%t err=%v", exact, err)
			}
		})
	}
}

// The yavc.app content release Dinah vendors (frontend/YAVC.md). Changing
// it means replacing frontend/yavc whole with another reviewed release.
const yavcReleaseDigest = "e1c7264c75e28a27e14ce88d8a00e9c2f615bb7bb51344e0c66ffe07fd6cf338"

// yavcReleaseOmitted are the release's files Dinah does not ship: its
// demonstration hosts and their Go module files. Its PUDL is checked
// against Dinah's own copy instead.
var yavcReleaseOmitted = map[string]bool{"go.mod": true, "go.sum": true, "lab": true, "workspace-lab": true}

type yavcAsset struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func TestTheVendoredYavcReleaseMatchesItsManifest(t *testing.T) {
	hostPudl, err := os.ReadFile(filepath.Join("frontend", "pudl", "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile(filepath.Join("frontend", "YAVC.md"))
	if err != nil {
		t.Fatal(err)
	}
	pins := yavcPudlPin.FindAllSubmatch(record, -1)
	if len(pins) != 1 {
		t.Fatal("YAVC.md must record one bundled PUDL release")
	}
	exactPudl, err := yavcPudlExact(strings.TrimSpace(string(hostPudl)), string(pins[0][1]))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("frontend", "yavc", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Kind         string         `json:"kind"`
		Version      int            `json:"version"`
		Digest       string         `json:"digest"`
		Entries      []string       `json:"entries"`
		Requirements map[string]any `json:"requirements"`
		Files        []yavcAsset    `json:"files"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Kind != "portable-content-release-set" || manifest.Version != 1 || manifest.Digest != yavcReleaseDigest {
		t.Fatalf("the manifest is not the pinned release: %s %d %s", manifest.Kind, manifest.Version, manifest.Digest)
	}
	// The aggregate digest is SHA-256 of the sorted file list as JSON, as
	// yavc.app's cmd/yavc-content writes it.
	sorted := append([]yavcAsset(nil), manifest.Files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	encoded, err := json.Marshal(sorted)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(encoded); hex.EncodeToString(sum[:]) != manifest.Digest {
		t.Fatal("the file list does not produce the manifest's digest")
	}
	listed := map[string]bool{}
	for _, f := range manifest.Files {
		top, rest, _ := strings.Cut(f.Path, "/")
		var local string
		switch {
		case yavcReleaseOmitted[top]:
			continue
		case top == "pudl":
			// A patch may precede the applet release's own intake. Equal
			// releases still require the original byte-for-byte check.
			if !exactPudl {
				continue
			}
			local = filepath.Join("frontend", "pudl", filepath.FromSlash(rest))
		default:
			local = filepath.Join("frontend", "yavc", filepath.FromSlash(f.Path))
			listed[f.Path] = true
		}
		got, err := os.ReadFile(local)
		if err != nil {
			t.Errorf("%s: %v", f.Path, err)
			continue
		}
		sum := sha256.Sum256(got)
		if len(got) != f.Bytes || hex.EncodeToString(sum[:]) != f.SHA256 {
			t.Errorf("%s differs from the release", f.Path)
		}
	}
	for _, entry := range manifest.Entries {
		if !listed[entry] {
			t.Errorf("entry %s is not shipped", entry)
		}
	}
	// Nothing is added to the release tree beyond its manifest.
	root := filepath.Join("frontend", "yavc")
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel != "manifest.json" && !listed[rel] {
			t.Errorf("%s is not in the release", path.Clean(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
