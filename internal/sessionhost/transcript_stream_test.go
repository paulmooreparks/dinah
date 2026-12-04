package sessionhost

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"encoding/json"
	"studio/internal/acp"
	"studio/internal/bus"
)

func TestTranscriptStreamMatchesMarshalBytesAndHash(t *testing.T) {
	row := ConversationMessage{TurnID: "turn", ItemID: "item", MessageComplete: true,
		Role: "delivered", Text: "quotes\"\\\n\t\x00<>&\u2028\u2029漢字😀\xff", Provider: "invented", SessionID: "chat", Kind: "warning",
		Images: []acp.ContentBlock{{Type: "image", Data: "aW52ZW50ZWQ=", MimeType: "image/png"},
			{Type: "resource", Resource: &acp.EmbeddedResource{URI: "invented:resource", Text: "<body>"}}},
		Delivered: &DeliveredMessage{ID: 42, Kind: "question", From: "invented", FromSession: "source", Workspace: "room",
			Time: "2026-01-01", Status: "delivered", Room: "group", RoomTitle: "Title", Prompt: "Prompt",
			AnswerOrigin: &bus.AnswerOrigin{Version: 1, RequestID: "request", MessageID: 9}}}
	full := Transcript{HandoffResource: &HistoryResource{Name: "continuation-fixture.md", SHA256: "invented-digest", Bytes: 42}, ParentHistory: []ConversationMessage{row}, Messages: []ConversationMessage{row, {Role: "tool", Text: "result"}}, StartedQueueIDs: []string{"queue", "<second>"}}
	// New scalar or collection fields must enter the differential corpus too.
	v := reflect.ValueOf(&full).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		switch field.Kind() {
		case reflect.String:
			field.SetString(v.Type().Field(i).Name + "\"\\<>&\u2028\xff")
		case reflect.Bool:
			field.SetBool(true)
		case reflect.Slice:
			if field.Len() == 0 {
				t.Fatalf("fixture omits collection %s", v.Type().Field(i).Name)
			}
		case reflect.Pointer:
			if field.IsNil() {
				t.Fatalf("fixture omits reference %s", v.Type().Field(i).Name)
			}
		default:
			t.Fatalf("add fixture coverage for %s", v.Type().Field(i).Name)
		}
	}
	fixtures := []Transcript{{}, {Messages: []ConversationMessage{}}, {ParentHistory: []ConversationMessage{}, StartedQueueIDs: []string{}}, full,
		{SessionID: "tool-layout", Messages: []ConversationMessage{{Role: "tool", Text: "completed result", ToolLayout: &ToolLayout{Version: 1, BodyEnd: 16, ContentParts: 1, HasContent: true}}}},
	}
	random := rand.New(rand.NewPCG(17, 29))
	for n := 0; n < 64; n++ {
		tr := Transcript{SessionID: fmt.Sprintf("invented-%d", n), Complete: n%2 == 0}
		for i := 0; i < random.IntN(16); i++ {
			data := make([]byte, random.IntN(1024))
			for j := range data {
				data[j] = byte(random.IntN(256))
			}
			message := ConversationMessage{Role: "agent", Text: string(data)}
			tr.Messages = append(tr.Messages, message)
			if i%2 == 0 {
				tr.ParentHistory = append(tr.ParentHistory, message)
			}
		}
		fixtures = append(fixtures, tr)
	}
	fixtures = append(fixtures, Transcript{SessionID: "large-row", Messages: []ConversationMessage{{Role: "tool", Text: strings.Repeat("<invented>\n", 1<<16)}}})
	for i := range fixtures {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			tr := &fixtures[i]
			want, err := json.Marshal(tr)
			if err != nil {
				t.Fatal(err)
			}
			var streamed bytes.Buffer
			if err = writeTranscriptJSON(&streamed, tr); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(streamed.Bytes(), want) {
				t.Fatal("streamed bytes differ from json.Marshal")
			}
			root := t.TempDir()
			if err = WriteTranscript(root, tr); err != nil {
				t.Fatal(err)
			}
			path := TranscriptPath(root, tr.SessionID)
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("published bytes differ from json.Marshal: %v", err)
			}
			wantHash := sha256.Sum256(want)
			confirmationFiles.Lock()
			cached, found := confirmationFiles.byPath[path]
			confirmationFiles.Unlock()
			if !found || cached.digest != wantHash || sha256.Sum256(got) != wantHash {
				t.Fatal("published or cached hash differs from json.Marshal")
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := CommittedTranscriptMetadata(path, info); !ok {
				t.Fatal("published metadata hint does not match the closed file")
			}
		})
	}
}

type transcriptChunkWriter struct {
	bytes, largest int
	remaining      int
	failure        error
}

func (w *transcriptChunkWriter) Write(p []byte) (int, error) {
	if w.failure != nil && len(p) > w.remaining {
		n := w.remaining
		w.remaining = 0
		return n, w.failure
	}
	w.remaining -= len(p)
	w.bytes += len(p)
	w.largest = max(w.largest, len(p))
	return len(p), nil
}

func TestTranscriptStreamWritesRowsIncrementally(t *testing.T) {
	tr := &Transcript{SessionID: "incremental"}
	for range 512 {
		tr.Messages = append(tr.Messages, ConversationMessage{Role: "agent", Text: strings.Repeat("invented", 512)})
	}
	w := &transcriptChunkWriter{}
	if err := writeTranscriptJSON(w, tr); err != nil {
		t.Fatal(err)
	}
	if w.bytes < 2<<20 || w.largest > 8<<10 {
		t.Fatalf("history was not emitted in row-sized pieces: bytes=%d largest=%d", w.bytes, w.largest)
	}
}

func TestTranscriptStreamPreservesSinkErrors(t *testing.T) {
	sentinel := errors.New("invented sink failure")
	tr := &Transcript{Messages: []ConversationMessage{{Text: "first"}, {Text: "second"}}}
	for _, boundary := range []int{0, 1, 32, 96, 150} {
		w := &transcriptChunkWriter{remaining: boundary, failure: sentinel}
		if err := writeTranscriptJSON(w, tr); !errors.Is(err, sentinel) {
			t.Fatalf("sink failure after %d bytes: %v", boundary, err)
		}
	}
	if err := writeTranscriptBytes(shortTranscriptWriter{}, []byte("value")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
}

type shortTranscriptWriter struct{}

func (shortTranscriptWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestTranscriptStreamFileFailureKeepsPublishedBytesAndHash(t *testing.T) {
	root := t.TempDir()
	tr := &Transcript{SessionID: "file-failure", Messages: []ConversationMessage{{Role: "agent", Text: "original"}}}
	if err := WriteTranscript(root, tr); err != nil {
		t.Fatal(err)
	}
	path := TranscriptPath(root, tr.SessionID)
	want, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	tr.Messages[0].Text = "replacement must not publish"
	if err = WriteTranscript(root, tr); err == nil {
		t.Fatal("blocked temporary file was accepted")
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("failed save changed the published file: %v", err)
	}
	confirmationFiles.Lock()
	cached := confirmationFiles.byPath[path]
	confirmationFiles.Unlock()
	if cached.digest != sha256.Sum256(want) {
		t.Fatal("failed save changed the published confirmation hash")
	}
}

func BenchmarkTranscriptSaveEncoding(b *testing.B) {
	for _, size := range []int{128 << 10, 81 << 20} {
		tr := &Transcript{SessionID: "invented-encoding-cost"}
		for remaining := size; remaining > 0; {
			n := min(remaining, 32<<10)
			tr.Messages = append(tr.Messages, ConversationMessage{Role: "agent", Text: strings.Repeat("x", n)})
			remaining -= n
		}
		for _, method := range []string{"marshal", "stream"} {
			b.Run(fmt.Sprintf("%d/%s", size, method), func(b *testing.B) {
				b.SetBytes(int64(size))
				b.ReportAllocs()
				for range b.N {
					if method == "marshal" {
						data, err := json.Marshal(tr)
						if err != nil {
							b.Fatal(err)
						}
						_ = sha256.Sum256(data)
					} else {
						digest := sha256.New()
						if err := writeTranscriptJSON(digest, tr); err != nil {
							b.Fatal(err)
						}
						_ = digest.Sum(nil)
					}
				}
			})
		}
	}
}

// The optional corpus is an already authorized temporary snapshot. This test
// opens its files read-only and reports no transcript text or file identities.
func TestTranscriptStreamPrivateCorpus(t *testing.T) {
	dir := os.Getenv("DINAH_TRANSCRIPT_STREAM_CORPUS")
	if dir == "" {
		t.Skip("an authorized temporary corpus was not supplied")
	}
	relative, err := filepath.Rel(os.TempDir(), dir)
	if err != nil || !filepath.IsAbs(dir) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		t.Fatal("corpus must be an absolute directory within the temporary folder")
	}
	var manifest struct {
		Files []struct {
			Name   string `json:"name"`
			Bytes  int64  `json:"bytes"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(dir), "manifest.json"))
	if err != nil || json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &manifest) != nil || len(manifest.Files) == 0 {
		t.Fatal("corpus manifest is unavailable or invalid")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(manifest.Files) {
		t.Fatal("corpus directory and complete manifest disagree")
	}
	seen := map[string]bool{}
	largest := 0
	for i, file := range manifest.Files {
		if filepath.Base(file.Name) != file.Name || seen[file.Name] || !strings.HasSuffix(file.Name, ".json") {
			t.Fatalf("invalid corpus manifest entry %d", i)
		}
		seen[file.Name] = true
		path := filepath.Join(dir, file.Name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("corpus entry %d is not a regular file", i)
		}
		raw, err := os.ReadFile(path)
		if err != nil || int64(len(raw)) != file.Bytes || !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(raw)), file.SHA256) {
			t.Fatalf("corpus entry %d does not match its captured size and hash", i)
		}
		largest = max(largest, len(raw))
		var transcript Transcript
		if err = json.Unmarshal(raw, &transcript); err != nil {
			t.Fatalf("corpus entry %d cannot be decoded", i)
		}
		expected, err := json.Marshal(&transcript)
		if err != nil {
			t.Fatalf("corpus entry %d cannot be marshalled", i)
		}
		comparison := &transcriptComparisonWriter{expected: expected}
		digest := sha256.New()
		if err = writeTranscriptJSON(io.MultiWriter(comparison, digest), &transcript); err != nil || comparison.offset != len(expected) {
			t.Fatalf("corpus entry %d has different streamed bytes", i)
		}
		wantHash := sha256.Sum256(expected)
		if !bytes.Equal(digest.Sum(nil), wantHash[:]) {
			t.Fatalf("corpus entry %d has a different streamed hash", i)
		}
	}
	t.Logf("TRANSCRIPT_STREAM_CORPUS files=%d largest_file_bytes=%d byte_matches=%d hash_matches=%d", len(manifest.Files), largest, len(manifest.Files), len(manifest.Files))
}

type transcriptComparisonWriter struct {
	expected []byte
	offset   int
}

func (w *transcriptComparisonWriter) Write(p []byte) (int, error) {
	if len(p) > len(w.expected)-w.offset || !bytes.Equal(p, w.expected[w.offset:w.offset+len(p)]) {
		return 0, errors.New("streamed bytes differ")
	}
	w.offset += len(p)
	return len(p), nil
}
