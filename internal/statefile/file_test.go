package statefile

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileOwnersDoNotShareWriteLock(t *testing.T) {
	dir := t.TempDir()
	first, second := NewFile(filepath.Join(dir, "one.json")), NewFile(filepath.Join(dir, "two.json"))
	first.mu.Lock()
	defer first.mu.Unlock()
	done := make(chan error, 1)
	go func() { done <- second.Write([]byte(`{"value":2}`)) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("unrelated file waited for another owner's lock")
	}
}

func TestFileOwnerRecoversPendingReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.json")
	before, after := []byte(`{"value":1}`), []byte(`{"value":2}`)
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	pending, err := json.Marshal(transaction{Version: 1, Previous: before, Next: after})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path+".pending", pending, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := NewFile(path).Read()
	if err != nil || !bytes.Equal(got, after) {
		t.Fatalf("recovery: %s %v", got, err)
	}
}
