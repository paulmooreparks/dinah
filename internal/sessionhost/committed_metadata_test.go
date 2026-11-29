package sessionhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCommittedMetadataCopiesInvalidationAndFailedReplace(t *testing.T) {
	dir := t.TempDir()
	tr := &Transcript{SessionID: "metadata", ParentSessionID: "first", Workspace: "example", Messages: []ConversationMessage{{Role: "agent", Text: "answer"}}}
	if err := WriteTranscript(dir, tr); err != nil {
		t.Fatal(err)
	}
	path := TranscriptPath(dir, tr.SessionID)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	meta, ok := CommittedTranscriptMetadata(path, info)
	if !ok || meta.Messages != 1 || meta.Head.ParentSessionID != "first" {
		t.Fatal(meta, ok)
	}
	meta.Head.ParentSessionID = "changed copy"
	tr.ParentSessionID = "changed input"
	again, ok := CommittedTranscriptMetadata(path, info)
	if !ok || again.Head.ParentSessionID != "first" {
		t.Fatal("metadata shared mutable input or result", again, ok)
	}
	data, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	replacement := path + ".replacement"
	if err := os.WriteFile(replacement, data, 0600); err != nil {
		t.Fatal(err)
	}
	stamp := info.ModTime().Add(time.Second)
	if err := os.Chtimes(replacement, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	changed, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := CommittedTranscriptMetadata(path, changed); ok {
		t.Fatal("external replacement retained committed metadata")
	}
	links, _ := ConversationLinks(dir)
	if links[tr.ParentSessionID] != tr.SessionID {
		t.Fatal("lineage did not reload external replacement", links)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := WriteTranscript(dir, tr); err == nil {
		t.Fatal("replacement over directory succeeded")
	}
	prior, ok := CommittedTranscriptMetadata(path, info)
	if !ok || prior.Head.ParentSessionID != "first" {
		t.Fatal("failed replacement published new metadata", prior, ok)
	}
}

func TestCommittedMetadataBudget(t *testing.T) {
	var cache transcriptMetadataCache
	info, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < committedMetadataEntries+20; i++ {
		cache.publish(filepath.Join("example", strings.Repeat("x", i+1)), &Transcript{SessionID: "example", Workspace: "folder"}, info)
	}
	if len(cache.files) > committedMetadataEntries || cache.bytes > committedMetadataBytes {
		t.Fatalf("unbounded cache: %d %d", len(cache.files), cache.bytes)
	}
	cache.publish("oversized", &Transcript{SessionID: "example", Workspace: strings.Repeat("x", committedMetadataBytes)}, info)
	if _, ok := cache.files["oversized"]; ok {
		t.Fatal("oversized metadata retained")
	}
	if len(cache.files) > committedMetadataEntries || cache.bytes > committedMetadataBytes {
		t.Fatal("oversized item broke budget")
	}
}
