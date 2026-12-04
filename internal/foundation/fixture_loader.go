//go:build foundationfixtures

package foundation

import (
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
	"time"
)

// FixtureStore deliberately uses the same append boundary as live capture.
// This test-tagged interface adds no production import or conversion route.
type FixtureStore interface {
	Appender
	CreateChat(context.Context, Chat) (Chat, error)
	AttachSession(context.Context, ProviderSession) error
}

type FixtureCopiedFile struct {
	Ordinal int    `json:"ordinal"`
	File    string `json:"file"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type FixtureCorpus struct {
	Version        int                 `json:"version"`
	ManifestSHA256 string              `json:"sourceManifestSHA256"`
	PrimaryCount   int                 `json:"primaryCount"`
	PrimaryBytes   int64               `json:"primaryBytes"`
	LargestBytes   int64               `json:"largestBytes"`
	SkippedCount   int                 `json:"skippedCount"`
	Files          []FixtureCopiedFile `json:"files"`
}

type FixtureLoadedChat struct {
	Ordinal int        `json:"ordinal"`
	ChatID  string     `json:"chatId"`
	Key     MessageKey `json:"key"`
	Bytes   int64      `json:"bytes,string"`
	SHA256  string     `json:"sha256"`
}

type FixtureLoadReport struct {
	Corpus         FixtureCorpus       `json:"corpus"`
	Chats          []FixtureLoadedChat `json:"chats"`
	ElapsedSeconds float64             `json:"elapsedSeconds"`
}

func fixtureRegularFile(root, name string) (*os.File, error) {
	if filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") || name == "." || name == "" {
		return nil, errors.New("fixture path is not a basename")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("fixture root must be a real directory")
	}
	path := filepath.Join(root, name)
	info, err = os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("fixture input must be a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, errors.New("fixture input identity changed")
	}
	return f, nil
}

type fixtureContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r fixtureContextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(b)
}

func fixtureDigest(ctx context.Context, reader io.Reader) (int64, string, error) {
	hash := sha256.New()
	n, err := io.CopyBuffer(hash, fixtureContextReader{ctx, reader}, make([]byte, 64<<10))
	return n, hex.EncodeToString(hash.Sum(nil)), err
}

// FixtureVerifyCopiedCorpus reads only the explicitly copied corpus. The source
// manifest's old profile location and alternative export fields are ignored.
func FixtureVerifyCopiedCorpus(ctx context.Context, root string) (FixtureCorpus, error) {
	var corpus FixtureCorpus
	f, err := fixtureRegularFile(root, "copy-inventory.json")
	if err != nil {
		return corpus, err
	}
	decode := json.NewDecoder(io.LimitReader(f, 1<<20))
	err = decode.Decode(&corpus)
	if err == nil {
		var extra any
		if decode.Decode(&extra) != io.EOF {
			err = errors.New("fixture inventory has trailing input")
		}
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return corpus, err
	}
	if corpus.Version != 1 || corpus.PrimaryCount <= 0 || corpus.PrimaryCount != len(corpus.Files) {
		return corpus, errors.New("invalid fixture inventory")
	}
	f, err = fixtureRegularFile(root, "manifest.json")
	if err != nil {
		return corpus, err
	}
	_, digest, err := fixtureDigest(ctx, f)
	err = errors.Join(err, f.Close())
	if err != nil {
		return corpus, err
	}
	if digest != corpus.ManifestSHA256 {
		return corpus, errors.New("copied manifest digest mismatch")
	}
	f, err = fixtureRegularFile(root, "manifest.json")
	if err != nil {
		return corpus, err
	}
	var manifest struct {
		Chats []struct {
			File  string `json:"file"`
			Bytes *int64 `json:"bytes"`
		} `json:"chats"`
	}
	decode = json.NewDecoder(io.LimitReader(f, 16<<20))
	err = decode.Decode(&manifest)
	if err == nil {
		var extra any
		if decode.Decode(&extra) != io.EOF {
			err = errors.New("copied manifest has trailing input")
		}
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return corpus, err
	}
	if len(manifest.Chats) != corpus.PrimaryCount {
		return corpus, errors.New("copied primary count differs from source manifest")
	}
	seen := map[string]bool{}
	var total, largest int64
	for i, file := range corpus.Files {
		if !strings.EqualFold(filepath.Ext(manifest.Chats[i].File), ".md") {
			return corpus, errors.New("primary manifest input is not Markdown")
		}
		if manifest.Chats[i].File == "" || manifest.Chats[i].Bytes != nil && *manifest.Chats[i].Bytes != file.Bytes {
			return corpus, errors.New("copied primary entry differs from source manifest")
		}
		if file.Ordinal != i+1 || file.Bytes < 0 || len(file.SHA256) != 64 || seen[strings.ToLower(file.File)] {
			return corpus, errors.New("invalid primary fixture entry")
		}
		seen[strings.ToLower(file.File)] = true
		f, err := fixtureRegularFile(root, file.File)
		if err != nil {
			return corpus, err
		}
		n, digest, err := fixtureDigest(ctx, f)
		err = errors.Join(err, f.Close())
		if err != nil {
			return corpus, err
		}
		if n != file.Bytes || digest != file.SHA256 {
			return corpus, fmt.Errorf("primary fixture %d digest or size mismatch", file.Ordinal)
		}
		if total > int64(^uint64(0)>>1)-n {
			return corpus, errors.New("fixture byte count overflow")
		}
		total += n
		largest = max(largest, n)
	}
	if total != corpus.PrimaryBytes || largest != corpus.LargestBytes {
		return corpus, errors.New("fixture inventory totals mismatch")
	}
	return corpus, nil
}

// FixtureLoadCopiedMarkdown keeps ambiguous Markdown as one opaque context
// message per export. No heading, fence, title or speaker is interpreted.
func FixtureLoadCopiedMarkdown(ctx context.Context, store FixtureStore, root, workspace string) (report FixtureLoadReport, err error) {
	start := time.Now()
	defer func() { report.ElapsedSeconds = time.Since(start).Seconds() }()
	corpus, err := FixtureVerifyCopiedCorpus(ctx, root)
	if err != nil {
		return report, err
	}
	report.Corpus = corpus
	for _, file := range corpus.Files {
		chatID := fmt.Sprintf("fixture-export-%04d-%s", file.Ordinal, file.SHA256[:16])
		chat, err := store.CreateChat(ctx, Chat{ID: chatID, Workspace: workspace, Title: fmt.Sprintf("Copied export %04d", file.Ordinal)})
		if err != nil {
			return report, err
		}
		sessionID := chat.ID + "-session"
		if err = store.AttachSession(ctx, ProviderSession{ID: sessionID, ChatID: chat.ID, Provider: "fixture", NativeID: "invented"}); err != nil {
			return report, err
		}
		f, err := fixtureRegularFile(root, file.File)
		if err != nil {
			return report, err
		}
		hash := sha256.New()
		reader := io.TeeReader(fixtureContextReader{ctx, f}, hash)
		metadata, _ := json.Marshal(struct {
			Fixture string `json:"fixture"`
			Ordinal int    `json:"ordinal"`
		}{"copied-markdown", file.Ordinal})
		key, appendErr := store.AppendMessage(ctx, MessageInput{ChatID: chat.ID, SessionID: sessionID, EventID: "copied-markdown-" + file.SHA256, Role: "context", Kind: "markdown", Metadata: metadata, Text: reader})
		err = errors.Join(appendErr, f.Close())
		if err != nil {
			return report, err
		}
		if hex.EncodeToString(hash.Sum(nil)) != file.SHA256 {
			return report, errors.New("copied export changed while loading; preserve this failed profile")
		}
		report.Chats = append(report.Chats, FixtureLoadedChat{Ordinal: file.Ordinal, ChatID: chat.ID, Key: key, Bytes: file.Bytes, SHA256: file.SHA256})
	}
	return report, nil
}
