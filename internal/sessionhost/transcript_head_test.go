package sessionhost

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type countedHeaderReader struct {
	r io.Reader
	n int
}

func (r *countedHeaderReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.n += n
	return n, err
}

func TestTranscriptHeadStopsBeforeMessages(t *testing.T) {
	prefix := `{"sessionId":"invented","provider":"codex","workspace":"C:\\invented","parentSessionId":"parent","pendingHandoff":true,"deleted":true,"messages":`
	r := &countedHeaderReader{r: io.MultiReader(strings.NewReader(prefix), strings.NewReader(strings.Repeat("x", 8<<20)))}
	h, err := readTranscriptHead(r, false)
	if err != nil || h.SessionID != "invented" || h.Provider != "codex" || h.Workspace != `C:\invented` || h.ParentSessionID != "parent" || !h.PendingHandoff || !h.Deleted {
		t.Fatalf("head: %+v %v", h, err)
	}
	if r.n > 4096 {
		t.Fatalf("header read %d bytes of the message body", r.n)
	}
}

func TestTranscriptHeadSkipsLegacyPayloadBeforeDeleted(t *testing.T) {
	tr := Transcript{SessionID: "invented", Provider: "codex", Workspace: "invented", ParentSessionID: "parent", PendingHandoff: true, Deleted: true,
		ParentHistory: []ConversationMessage{{Role: "agent", Text: strings.Repeat(`invented \" } [ text `, 1<<17)}}}
	data, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	h, err := readTranscriptHead(strings.NewReader(string(data)), false)
	if err != nil || h.SessionID != tr.SessionID || !h.Deleted || !h.PendingHandoff || h.ParentSessionID != tr.ParentSessionID {
		t.Fatalf("legacy head: %+v %v", h, err)
	}
	workspaceReader := &countedHeaderReader{r: strings.NewReader(string(data))}
	h, err = readTranscriptHead(workspaceReader, true)
	if err != nil || h.Workspace != "invented" || workspaceReader.n > 4096 {
		t.Fatalf("workspace read: %+v %v, %d bytes", h, err, workspaceReader.n)
	}
}

func TestTranscriptHeadRejectsInvalidMetadata(t *testing.T) {
	for _, data := range []string{`invalid`, `{"sessionId":42}`, `{"deleted":"true"}`, `{"workspace":"unfinished`, `{"ignored":[}]}`, `{"sessionId":"` + strings.Repeat("x", 256<<10) + `"}`} {
		if _, err := readTranscriptHead(strings.NewReader(data), false); err == nil {
			t.Fatalf("invalid metadata accepted: %.50s", data)
		}
	}
	dir := t.TempDir()
	p := TranscriptPath(dir, "expected")
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"sessionId":"different","workspace":"invented","messages":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadTranscriptHead(dir, "expected"); err == nil {
		t.Fatal("head accepted a different identity")
	}
	if _, err := ReadTranscriptWorkspace(dir, "expected"); err == nil {
		t.Fatal("route accepted a different identity")
	}
}

func BenchmarkTranscriptHeadLargeMessages(b *testing.B) {
	data := `{"sessionId":"invented","workspace":"invented","messages":[{"text":"` + strings.Repeat("x", 8<<20) + `"}]}`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := readTranscriptHead(strings.NewReader(data), false); err != nil {
			b.Fatal(err)
		}
	}
}
