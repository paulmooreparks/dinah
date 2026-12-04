//go:build foundationfixtures

package foundation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func engineFixtureStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	if err := InitFresh(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	store, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store, root
}

func engineFixtureSession(t *testing.T, s *Store, id string) string {
	t.Helper()
	ctx := t.Context()
	chat, err := s.CreateChat(ctx, Chat{ID: id, Workspace: t.TempDir(), Title: "Invented fixture"})
	if err != nil {
		t.Fatal(err)
	}
	session := id + "-session"
	if err = s.AttachSession(ctx, ProviderSession{ID: session, ChatID: chat.ID, Provider: "fixture", NativeID: "invented"}); err != nil {
		t.Fatal(err)
	}
	return session
}

func engineReadDigest(t *testing.T, s *Store, key MessageKey, kind string) (int64, string) {
	t.Helper()
	hash := sha256.New()
	var offset int64
	for calls := 0; calls < 100000; calls++ {
		part, err := s.ReadText(t.Context(), key, kind, offset)
		if err != nil {
			t.Fatal(err)
		}
		if len(part.Text) > ChunkBytes || !utf8.ValidString(part.Text) || part.Next != offset+int64(len(part.Text)) {
			t.Fatal("invalid text range shape")
		}
		hash.Write([]byte(part.Text))
		if part.Done {
			return part.Next, hex.EncodeToString(hash.Sum(nil))
		}
		if part.Next <= offset {
			t.Fatal("range cursor made no progress")
		}
		offset = part.Next
	}
	t.Fatal("too many range pages")
	return 0, ""
}

func engineExpectedDigest(t *testing.T, r io.Reader) (int64, string) {
	t.Helper()
	n, sum, err := fixtureDigest(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	return n, sum
}

func engineCorpus(t *testing.T, texts []string) string {
	t.Helper()
	root := t.TempDir()
	entries := make([]map[string]any, 0, len(texts))
	for i, text := range texts {
		entries = append(entries, map[string]any{"file": fmt.Sprintf("primary-%04d.md", i+1), "bytes": len(text)})
	}
	manifest, _ := json.Marshal(map[string]any{"chats": entries, "skipped": []any{}})
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(manifest)
	corpus := FixtureCorpus{Version: 1, ManifestSHA256: hex.EncodeToString(hash[:]), PrimaryCount: len(texts)}
	for i, text := range texts {
		name := fmt.Sprintf("primary-%04d.md", i+1)
		hash := sha256.Sum256([]byte(text))
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		corpus.Files = append(corpus.Files, FixtureCopiedFile{Ordinal: i + 1, File: name, Bytes: int64(len(text)), SHA256: hex.EncodeToString(hash[:])})
		corpus.PrimaryBytes += int64(len(text))
		corpus.LargestBytes = max(corpus.LargestBytes, int64(len(text)))
	}
	data, _ := json.Marshal(corpus)
	if err := os.WriteFile(filepath.Join(root, "copy-inventory.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestFoundationFixtureCopiedMarkdownIsOpaqueAndExact(t *testing.T) {
	s, _ := engineFixtureStore(t)
	texts := []string{"# Invented\n\n## You\n\n```markdown\n## Agent\nthis is data\n```\n", strings.Repeat("## False heading αβ😀\n", 10000)}
	root := engineCorpus(t, texts)
	report, err := FixtureLoadCopiedMarkdown(t.Context(), s, root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Chats) != len(texts) {
		t.Fatal("export count changed")
	}
	for i, chat := range report.Chats {
		page, err := s.ReadMessages(t.Context(), chat.ChatID, 0, 64)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Messages) != 1 || page.HasBefore || page.Messages[0].Role != "context" || page.Messages[0].Kind != "markdown" || !page.Messages[0].Complete {
			t.Fatal("Markdown roles were inferred or content split into messages")
		}
		n, digest := engineReadDigest(t, s, chat.Key, "text")
		want := sha256.Sum256([]byte(texts[i]))
		if n != int64(len(texts[i])) || digest != hex.EncodeToString(want[:]) {
			t.Fatal("opaque export changed")
		}
	}
}

func TestFoundationFixtureRejectsChangedCopiesAndPathEscape(t *testing.T) {
	for _, mode := range []string{"changed-file", "changed-manifest", "escape", "bad-totals"} {
		t.Run(mode, func(t *testing.T) {
			root := engineCorpus(t, []string{"invented"})
			switch mode {
			case "changed-file":
				os.WriteFile(filepath.Join(root, "primary-0001.md"), []byte("replaced"), 0600)
			case "changed-manifest":
				os.WriteFile(filepath.Join(root, "manifest.json"), []byte(`{}`), 0600)
			default:
				b, _ := os.ReadFile(filepath.Join(root, "copy-inventory.json"))
				var c FixtureCorpus
				json.Unmarshal(b, &c)
				if mode == "escape" {
					c.Files[0].File = "../outside.md"
				} else {
					c.PrimaryBytes++
				}
				b, _ = json.Marshal(c)
				os.WriteFile(filepath.Join(root, "copy-inventory.json"), b, 0600)
			}
			if _, err := FixtureVerifyCopiedCorpus(t.Context(), root); err == nil {
				t.Fatal("invalid copied corpus accepted")
			}
		})
	}
}

type engineFragmentReader struct {
	reader io.Reader
	max    int
}

func (r engineFragmentReader) Read(b []byte) (int, error) {
	return r.reader.Read(b[:min(len(b), r.max)])
}

func TestFoundationFixtureGiantScalarBoundariesAndTypedFields(t *testing.T) {
	s, _ := engineFixtureStore(t)
	session := engineFixtureSession(t, s, "boundary-chat")
	for _, size := range []int64{0, 1, ChunkBytes - 1, ChunkBytes, ChunkBytes + 1, 2*ChunkBytes + 3, 1<<20 + 1} {
		reader, _ := FixtureGiantText(size)
		key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: "boundary-chat", SessionID: session, EventID: fmt.Sprint(size), Role: "agent", Kind: "text", Text: engineFragmentReader{reader, 3}})
		if err != nil {
			t.Fatal(err)
		}
		reader, _ = FixtureGiantText(size)
		wantN, want := engineExpectedDigest(t, reader)
		n, got := engineReadDigest(t, s, key, "text")
		if n != wantN || got != want {
			t.Fatal("scalar boundary lost data", size)
		}
	}
	report, err := FixtureLoadGiantFields(t.Context(), s, t.TempDir(), 2<<20+3, 1<<20+1)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"text", "tool_input", "tool_output", "structured_metadata"} {
		var reader io.Reader
		size := report.TypedBytes
		if kind == "text" {
			size = report.TextBytes
		}
		if kind == "tool_input" || kind == "structured_metadata" {
			reader, _ = FixtureStructuredText(size)
		} else {
			reader, _ = FixtureGiantText(size)
		}
		wantN, want := engineExpectedDigest(t, reader)
		n, got := engineReadDigest(t, s, report.Key, kind)
		if n != wantN || got != want {
			t.Fatal("typed field changed", kind)
		}
	}
}

type engineFailReader struct{}

func (engineFailReader) Read([]byte) (int, error) { return 0, errors.New("invented input failure") }

func TestFoundationFixtureReplayIdentityAndInterruptedAppend(t *testing.T) {
	s, _ := engineFixtureStore(t)
	session := engineFixtureSession(t, s, "replay-chat")
	in := MessageInput{ChatID: "replay-chat", SessionID: session, EventID: "complete", Role: "you", Kind: "text", Text: strings.NewReader("original")}
	key, err := s.AppendMessage(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	in.Text = strings.NewReader("original")
	again, err := s.AppendMessage(t.Context(), in)
	if err != nil || again != key {
		t.Fatal("completed replay duplicated", err)
	}
	r, _ := FixtureGiantText(2 << 20)
	partial, err := s.AppendMessage(t.Context(), MessageInput{ChatID: "replay-chat", SessionID: session, EventID: "partial", Role: "agent", Kind: "text", Text: io.MultiReader(r, engineFailReader{})})
	if err == nil {
		t.Fatal("input failure lost")
	}
	n, digest := engineReadDigest(t, s, partial, "text")
	if n == 0 {
		t.Fatal("no durable committed prefix")
	}
	if _, err = s.AppendMessage(t.Context(), MessageInput{ChatID: "replay-chat", SessionID: session, EventID: "partial", Role: "agent", Text: strings.NewReader("replacement")}); !errors.Is(err, ErrIncompleteReplay) {
		t.Fatal("incomplete replay did not refuse", err)
	}
	afterN, afterDigest := engineReadDigest(t, s, partial, "text")
	if n != afterN || digest != afterDigest {
		t.Fatal("incomplete replay mutated its prefix")
	}
	page, err := s.ReadMessages(t.Context(), "replay-chat", 0, 64)
	if err != nil || len(page.Messages) != 2 || !page.Messages[0].Complete || page.Messages[1].Complete {
		t.Fatal("completion state incorrect", err)
	}
}

func TestFoundationFixtureReplayIdentityIsSessionScoped(t *testing.T) {
	s, _ := engineFixtureStore(t)
	for _, chat := range []string{"scope-a", "scope-b"} {
		session := engineFixtureSession(t, s, chat)
		key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: chat, SessionID: session, EventID: "same-provider-event", Role: "you", Text: strings.NewReader(chat)})
		if err != nil || key.ChatID != chat {
			t.Fatal("event identity leaked between sessions", err)
		}
		if _, err = s.AppendMessage(t.Context(), MessageInput{ChatID: chat, SessionID: session, EventID: "attributed-correction", Role: "agent", Kind: "correction", Text: strings.NewReader("Corrected by the receiving agent")}); err != nil {
			t.Fatal(err)
		}
		page, err := s.ReadMessages(t.Context(), chat, 0, 64)
		if err != nil || len(page.Messages) != 2 || page.Messages[0].Text != chat || page.Messages[1].Kind != "correction" {
			t.Fatal("correction rewrote completed text", err)
		}
	}
	if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: "scope-b", SessionID: "scope-a-session", EventID: "same-provider-event", Role: "you", Text: strings.NewReader("wrong chat")}); !errors.Is(err, ErrInvalid) {
		t.Fatal("replay identity crossed chat ownership", err)
	}
}

type engineCallbackWriter struct {
	called   bool
	callback func() error
	sink     io.Writer
}

func (w *engineCallbackWriter) Write(b []byte) (int, error) {
	if !w.called {
		w.called = true
		if err := w.callback(); err != nil {
			return 0, err
		}
	}
	return w.sink.Write(b)
}

func TestFoundationFixtureExportReleasesQueriesBeforeSinkAndHonorsFence(t *testing.T) {
	s, _ := engineFixtureStore(t)
	session := engineFixtureSession(t, s, "export-chat")
	for i := 1; i <= 3; i++ {
		if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: "export-chat", SessionID: session, EventID: fmt.Sprint(i), Role: "you", Text: strings.NewReader(fmt.Sprintf("original %d", i))}); err != nil {
			t.Fatal(err)
		}
	}
	s.db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var sink bytes.Buffer
	w := &engineCallbackWriter{sink: &sink, callback: func() error {
		_, err := s.AppendMessage(ctx, MessageInput{ChatID: "export-chat", SessionID: session, EventID: "during-export", Role: "agent", Text: strings.NewReader("later")})
		return err
	}}
	if err := s.WriteMarkdown(ctx, "export-chat", 3, w); err != nil {
		t.Fatal("export held a query while calling its sink", err)
	}
	if !w.called || strings.Contains(sink.String(), "later") {
		t.Fatal("export fence changed")
	}
	for i := 1; i <= 3; i++ {
		if !strings.Contains(sink.String(), fmt.Sprintf("original %d", i)) {
			t.Fatal("export omitted committed text")
		}
	}
}

func TestFoundationFixturePageBudgetCountsMetadataAndEscaping(t *testing.T) {
	s, _ := engineFixtureStore(t)
	session := engineFixtureSession(t, s, "escaped-pages")
	metadata, _ := json.Marshal(map[string]string{"fixture": strings.Repeat("<", 1000)})
	if len(metadata) > MetadataBytes {
		t.Fatal("invented metadata is outside the approved limit")
	}
	for i := 1; i <= 80; i++ {
		if _, err := s.AppendMessage(t.Context(), MessageInput{ChatID: "escaped-pages", SessionID: session, EventID: fmt.Sprint(i), Role: "agent", Kind: "text", Metadata: metadata, Text: strings.NewReader(strings.Repeat("<>&\"", 700))}); err != nil {
			t.Fatal(err)
		}
	}
	var before int64
	expected := 80
	shrunk := false
	for {
		page, err := s.ReadMessages(t.Context(), "escaped-pages", before, 64)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(page)
		if err != nil {
			t.Fatal(err)
		}
		if len(encoded) > 256<<10 || len(page.Messages) == 0 {
			t.Fatal("encoded page exceeds budget or loses all rows")
		}
		if page.HasBefore && len(page.Messages) < 64 {
			shrunk = true
		}
		for i := len(page.Messages) - 1; i >= 0; i-- {
			m := page.Messages[i]
			if m.Seq != int64(expected) || len(m.Text) > 2048 || !utf8.ValidString(m.Text) || !bytes.Equal(m.Metadata, metadata) {
				t.Fatal("escaped page oracle mismatch")
			}
			expected--
		}
		if !page.HasBefore {
			break
		}
		if page.Before <= 0 || before > 0 && page.Before >= before {
			t.Fatal("escaped cursor stalled")
		}
		before = page.Before
	}
	if !shrunk || expected != 0 {
		t.Fatal("byte-budget paging did not preserve all rows")
	}
}

func TestFoundationFixture80000Messages(t *testing.T) {
	root := os.Getenv("DINAH_FOUNDATION_FIXTURE_RUN")
	profile := os.Getenv("DINAH_FOUNDATION_FIXTURE_PROFILE")
	if root == "" && profile == "" {
		t.Skip("set an owned TEMP run directory for the explicit 80,000-message oracle")
	}
	preloaded := profile != ""
	var err error
	if preloaded {
		engineOwnedEvidencePath(t, profile)
		root = filepath.Dir(profile)
	} else {
		engineOwnedEvidencePath(t, root)
		if err = os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
		profile, err = os.MkdirTemp(root, "ordered-80000-")
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Log("preserved fixture profile", profile)
	if !preloaded {
		if err = InitFresh(t.Context(), profile); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(t.Context(), profile)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	report := FixtureSyntheticReport{ChatID: "fixture-ordered-messages", SessionID: "fixture-ordered-messages-session", Count: FixtureMessageCount}
	if !preloaded {
		report, err = FixtureLoadSyntheticMessages(t.Context(), s, filepath.Join(root, "workspace"), FixtureMessageCount)
		if err != nil {
			t.Fatal(err)
		}
	}
	if report.Count != FixtureMessageCount {
		t.Fatal("incorrect fixture count")
	}
	start := time.Now()
	expected := FixtureMessageCount
	var before int64
	pages := 0
	var observedBytes int64
	var first, last MessageKey
	for {
		page, err := s.ReadMessages(t.Context(), report.ChatID, before, 64)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(page)
		if len(encoded) > 256<<10 || len(page.Messages) > 64 || len(page.Messages) == 0 {
			t.Fatal("invalid bounded page")
		}
		for i := len(page.Messages) - 1; i >= 0; i-- {
			m := page.Messages[i]
			want := FixtureMessageText(expected)
			if m.Seq != int64(expected) || m.Text != want || m.TextBytes != int64(len(want)) || !m.Complete {
				t.Fatal("ordered fixture mismatch at ordinal", expected)
			}
			observedBytes += m.TextBytes
			if first.Seq == 0 || m.Seq < first.Seq {
				first = m.MessageKey
			}
			if m.Seq > last.Seq {
				last = m.MessageKey
			}
			expected--
		}
		pages++
		if !page.HasBefore {
			break
		}
		if page.Before <= 0 || before > 0 && page.Before >= before {
			t.Fatal("page cursor did not progress")
		}
		before = page.Before
	}
	if expected != 0 {
		t.Fatal("fixture rows omitted", expected)
	}
	for _, ordinal := range []int{1, 40000, 80000} {
		role := "you"
		if ordinal%2 == 0 {
			role = "agent"
		}
		key, err := s.AppendMessage(t.Context(), MessageInput{ChatID: report.ChatID, SessionID: report.SessionID, EventID: fmt.Sprintf("synthetic-%08d", ordinal), Role: role, Text: strings.NewReader(FixtureMessageText(ordinal))})
		if err != nil || key.Seq != int64(ordinal) {
			t.Fatal("large replay identity changed", err)
		}
	}
	result := struct {
		Preloaded      bool       `json:"preloaded"`
		Count          int        `json:"count"`
		Bytes          int64      `json:"bytes,string"`
		First          MessageKey `json:"first"`
		Last           MessageKey `json:"last"`
		Pages          int        `json:"pages"`
		ReadSeconds    float64    `json:"readSeconds"`
		NewLoadSeconds *float64   `json:"newLoadSeconds,omitempty"`
	}{Preloaded: preloaded, Count: report.Count, Bytes: observedBytes, First: first, Last: last, Pages: pages, ReadSeconds: time.Since(start).Seconds()}
	if !preloaded {
		result.NewLoadSeconds = &report.ElapsedSeconds
	}
	engineWriteEvidence(t, filepath.Dir(profile), "fixture-oracle-", result)
	t.Logf("messages=%d pages=%d preloaded=%t readSeconds=%.3f", report.Count, pages, preloaded, result.ReadSeconds)
}

func engineWriteEvidence(t *testing.T, root, prefix string, result any) {
	t.Helper()
	file, err := os.CreateTemp(root, prefix+"*.json")
	if err != nil {
		t.Fatal(err)
	}
	encode := json.NewEncoder(file)
	encode.SetIndent("", "  ")
	err = encode.Encode(result)
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		t.Fatal(err)
	}
	t.Log("preserved oracle evidence", file.Name())
}

func engineOwnedEvidencePath(t *testing.T, path string) {
	t.Helper()
	if !filepath.IsAbs(path) {
		t.Fatal("fixture evidence path must be absolute")
	}
	rel, err := filepath.Rel(os.TempDir(), path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		t.Fatal("fixture evidence path must stay under TEMP")
	}
}

func TestFoundationFixtureCopiedCorpusRoundTrip(t *testing.T) {
	profile, corpus := os.Getenv("DINAH_FOUNDATION_FIXTURE_PROFILE"), os.Getenv("DINAH_FOUNDATION_FIXTURE_CORPUS")
	if profile == "" || corpus == "" {
		t.Skip("set the owned loaded profile and copied corpus for real-scale round-trip verification")
	}
	engineOwnedEvidencePath(t, profile)
	engineOwnedEvidencePath(t, corpus)
	inventory, err := FixtureVerifyCopiedCorpus(t.Context(), corpus)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), profile)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := time.Now()
	for _, file := range inventory.Files {
		chatID := fmt.Sprintf("fixture-export-%04d-%s", file.Ordinal, file.SHA256[:16])
		page, err := s.ReadMessages(t.Context(), chatID, 0, 64)
		if err != nil {
			t.Fatal("copied chat read failed at ordinal", file.Ordinal)
		}
		if len(page.Messages) != 1 || page.HasBefore || page.Messages[0].Role != "context" || !page.Messages[0].Complete {
			t.Fatal("copied export shape changed at ordinal", file.Ordinal)
		}
		n, digest := engineReadDigest(t, s, page.Messages[0].MessageKey, "text")
		if n != file.Bytes || digest != file.SHA256 {
			t.Fatal("copied export round-trip mismatch at ordinal", file.Ordinal)
		}
	}
	result := struct {
		Count       int     `json:"count"`
		Bytes       int64   `json:"bytes"`
		ReadSeconds float64 `json:"readSeconds"`
	}{inventory.PrimaryCount, inventory.PrimaryBytes, time.Since(start).Seconds()}
	engineWriteEvidence(t, filepath.Dir(profile), "corpus-oracle-", result)
	t.Logf("primaryCount=%d primaryBytes=%d readSeconds=%.3f", result.Count, result.Bytes, result.ReadSeconds)
}
