package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func publicationProbe(t *testing.T) *nativeStartupProbe {
	t.Helper()
	p := &nativeStartupProbe{path: filepath.Join(t.TempDir(), "entry.json"), began: time.Now(), phases: map[string]float64{}, calls: map[string]nativeStartupCall{}}
	t.Cleanup(p.close)
	return p
}

func TestNativeStartupPublisherRefusesExistingFileAndLink(t *testing.T) {
	for _, link := range []bool{false, true} {
		t.Run(map[bool]string{false: "file", true: "hard-link"}[link], func(t *testing.T) {
			p := publicationProbe(t)
			keep := []byte("retained existing bytes")
			sentinel := p.path
			if link {
				sentinel = filepath.Join(filepath.Dir(p.path), "sentinel")
			}
			if err := os.WriteFile(sentinel, keep, 0600); err != nil {
				t.Fatal(err)
			}
			if link {
				if err := os.Link(sentinel, p.path); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.write(); err == nil || p.publicationError == "" {
				t.Fatal("existing destination was not refused or failure was not retained")
			}
			got, err := os.ReadFile(sentinel)
			if err != nil || !bytes.Equal(got, keep) {
				t.Fatal("existing destination was changed", err)
			}
		})
	}
}

func TestNativeStartupPublisherTruncatesAndCloses(t *testing.T) {
	p := publicationProbe(t)
	p.calls["ReadUIState"] = nativeStartupCall{Started: 1, Completed: 1}
	if err := p.write(); err != nil {
		t.Fatal(err)
	}
	delete(p.calls, "ReadUIState")
	if err := p.write(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Calls map[string]nativeStartupCall `json:"calls"`
	}
	if err = json.Unmarshal(before, &v); err != nil || len(v.Calls) != 0 {
		t.Fatal("shorter report retained old trailing bytes", err)
	}
	p.close()
	if err = p.write(); err == nil {
		t.Fatal("closed publisher reopened its destination")
	}
	after, err := os.ReadFile(p.path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("closed publisher changed its report", err)
	}
}
