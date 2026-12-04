package agents

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"studio/internal/layout"
)

// MaxProviderText bounds returned text before and after UTF-8 replacement.
const MaxProviderText = 1 << 20

//go:embed read.go
var HandoffReadSource []byte

const UTF8ReplacementNote = "[Invalid UTF-8 sequences were replaced with U+FFFD.]\n"

var errProviderTextSize = errors.New("the requested text exceeds the 1 MiB response limit; use line and limit to request a smaller section")

type ProtectedReadError struct{ Path, Reason string }

func (e *ProtectedReadError) Error() string { return "this file is protected: " + e.Reason }

// ReadTextFile preserves ordinary filesystem access while withholding protected
// settings. It returns only a bounded selected range, never a truncated result.
func ReadTextFile(ctx context.Context, l layout.Layout, path string, managedRoots []string, line, limit *int) (string, error) {
	return ReadTextFileChecked(ctx, l, path, managedRoots, line, limit, nil)
}

// ReadTextFileChecked evaluates additional policy on the final canonical path
// before the identity-safe open. It never returns content from an unchecked path.
func ReadTextFileChecked(ctx context.Context, l layout.Layout, path string, managedRoots []string, line, limit *int, check func(string) error, identityChecks ...func([]os.FileInfo) error) (string, error) {
	if err := ValidateLineRange(line, limit); err != nil {
		return "", err
	}
	path, err := NormalizeFilePath(path)
	if err != nil {
		return "", err
	}
	if reason := ProtectedPath(l, path, managedRoots...); reason != "" {
		return "", &ProtectedReadError{Path: path, Reason: reason}
	}
	resolved, err := ResolveFilePath(path)
	if err != nil {
		return "", err
	}
	if reason := ProtectedPath(l, resolved, managedRoots...); reason != "" {
		return "", &ProtectedReadError{Path: resolved, Reason: reason}
	}
	if check != nil {
		if err := check(resolved); err != nil {
			return "", err
		}
	}
	base := filepath.VolumeName(resolved) + string(filepath.Separator)
	rel, err := filepath.Rel(base, resolved)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", errors.New("a regular file path is required")
	}
	file, err := openReadFileChecked(base, rel, func(chain []os.FileInfo) error {
		if err := protectedIdentity(l, chain, managedRoots...); err != nil {
			return &ProtectedReadError{Path: resolved, Reason: err.Error()}
		}
		for _, check := range identityChecks {
			if err := check(chain); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	defer file.Close()
	return readTextRange(ctx, file, line, limit)
}

// OpenCatalogFile rejects symbolic-link aliases, including ancestors, for a
// purpose-specific catalogue read. It grants no general provider file authority.
func OpenCatalogFile(path string) (*os.File, error) {
	path, err := NormalizeFilePath(path)
	if err != nil {
		return nil, err
	}
	if err := checkCatalogComponents(path); err != nil {
		return nil, err
	}
	base := filepath.VolumeName(path) + string(filepath.Separator)
	rel, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return nil, errors.New("a regular catalogue file is required")
	}
	return openReadFile(base, rel)
}

// Open every directory through its parent's handle and compare identities.
// A concurrently replaced directory or final file cannot redirect this read.
func openReadFile(base, rel string) (*os.File, error) {
	return openReadFileChecked(base, rel, nil)
}

func openReadFileChecked(base, rel string, check func([]os.FileInfo) error) (*os.File, error) {
	return openObjectChecked(base, rel, false, check)
}

func openObjectChecked(base, rel string, directories bool, check func([]os.FileInfo) error) (*os.File, error) {
	return openObjectSnapshotChecked(base, rel, directories, check, snapshotOpenedIdentity)
}

func openObjectSnapshotChecked(base, rel string, directories bool, check func([]os.FileInfo) error, capture func(*os.File, os.FileInfo) (os.FileInfo, error)) (*os.File, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer func() { root.Close() }()
	info, err := rootIdentitySnapshot(root, capture)
	if err != nil {
		return nil, err
	}
	chain := []os.FileInfo{info}
	parts := strings.Split(rel, string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		before, err := root.Lstat(part)
		if err != nil || !before.IsDir() || before.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("the file directory changed or redirects through a symbolic link")
		}
		next, err := root.OpenRoot(part)
		if err != nil {
			return nil, err
		}
		opened, err := next.Stat(".")
		if err != nil || !os.SameFile(before, opened) {
			next.Close()
			return nil, errors.New("the file directory changed")
		}
		captured, err := rootIdentitySnapshot(next, capture)
		if err != nil {
			next.Close()
			return nil, err
		}
		chain = append(chain, captured)
		root.Close()
		root = next
	}
	name := parts[len(parts)-1]
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() && !(directories && before.IsDir()) {
		return nil, errors.New("only regular text files can be read")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || (!opened.Mode().IsRegular() && !(directories && opened.IsDir())) || !os.SameFile(before, opened) {
		file.Close()
		return nil, errors.New("the file changed while opening it")
	}
	captured, err := capture(file, opened)
	if err != nil {
		file.Close()
		return nil, err
	}
	chain = append(chain, captured)
	if check != nil {
		if err := check(chain); err != nil {
			file.Close()
			return nil, err
		}
	}
	return file, nil
}

// ReadProviderTextRange retains the provider's existing line and 1 MiB response
// contract. The caller must authorize and confine the supplied source first.
func ReadProviderTextRange(ctx context.Context, file io.Reader, line, limit *int) (string, error) {
	return readTextRange(ctx, file, line, limit)
}

func readTextRange(ctx context.Context, file io.Reader, line, limit *int) (string, error) {
	if err := ValidateLineRange(line, limit); err != nil {
		return "", err
	}
	start := 1
	if line != nil {
		start = *line
	}
	reader := bufio.NewReaderSize(file, 32<<10)
	var data []byte
	current, selected := 1, 0
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fragment, err := reader.ReadSlice('\n')
		if current >= start {
			if len(data)+len(fragment) > MaxProviderText {
				return "", errProviderTextSize
			}
			data = append(data, fragment...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil && err != io.EOF {
			return "", err
		}
		if current >= start {
			selected++
			if limit != nil && selected >= *limit {
				break
			}
		}
		if err == io.EOF {
			if current < start {
				return "", errors.New("line is past the end of the file")
			}
			break
		}
		current++
	}
	content := string(data)
	if !utf8.Valid(data) {
		content = UTF8ReplacementNote + strings.ToValidUTF8(content, "\uFFFD")
	}
	if len(content) > MaxProviderText {
		return "", errProviderTextSize
	}
	return content, nil
}

// CheckOpenedFile verifies a source handle against a second identity-safe walk.
// No contents are read by this function.
func CheckOpenedFile(path string, file *os.File, check func([]os.FileInfo) error) error {
	return checkOpenedPath(path, file, false, check)
}

// CheckOpenedPath also permits directory metadata handles.
func CheckOpenedPath(path string, file *os.File, check func([]os.FileInfo) error) error {
	return checkOpenedPath(path, file, true, check)
}

func checkOpenedPath(path string, file *os.File, directories bool, check func([]os.FileInfo) error) error {
	resolved, err := ResolveFilePath(path)
	if err != nil {
		return err
	}
	base := filepath.VolumeName(resolved) + string(filepath.Separator)
	rel, err := filepath.Rel(base, resolved)
	if err != nil || !filepath.IsLocal(rel) && rel != "." || rel == "." && !directories {
		return errors.New("a local file path is required")
	}
	checked, err := openObjectChecked(base, rel, directories, check)
	if err != nil {
		return err
	}
	defer checked.Close()
	a, err := file.Stat()
	if err != nil {
		return err
	}
	b, err := checked.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(a, b) {
		return errors.New("the source file identity changed")
	}
	return nil
}

// OpenIdentityPath returns a held local file or directory for policy metadata.
func OpenIdentityPath(path string) (*os.File, error) {
	resolved, err := ResolveFilePath(path)
	if err != nil {
		return nil, err
	}
	base := filepath.VolumeName(resolved) + string(filepath.Separator)
	rel, err := filepath.Rel(base, resolved)
	if err != nil || !filepath.IsLocal(rel) && rel != "." {
		return nil, errors.New("a local object path is required")
	}
	return openObjectChecked(base, rel, true, nil)
}

const HandoffPageBytes = 16 << 10

type HandoffMatch struct {
	Offset      int64  `json:"offset"`
	MatchOffset int64  `json:"matchOffset"`
	Text        string `json:"text"`
	Truncated   bool   `json:"truncated"`
}
type HandoffPage struct {
	Export     string         `json:"export"`
	Offset     int64          `json:"offset"`
	NextOffset int64          `json:"nextOffset"`
	TotalBytes int64          `json:"totalBytes"`
	EOF        bool           `json:"eof"`
	Truncated  bool           `json:"truncated"`
	Text       string         `json:"text,omitempty"`
	Matches    []HandoffMatch `json:"matches,omitempty"`
}

func handoffFits(p HandoffPage) bool {
	b, err := json.Marshal(p)
	return err == nil && len(b) <= HandoffPageBytes
}
func handoffOffset(ctx context.Context, f io.ReaderAt, total, offset int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if total < 0 || offset < 0 || offset > total {
		return errors.New("the handoff byte offset is outside the current export")
	}
	if offset < total {
		var b [1]byte
		if _, err := f.ReadAt(b[:], offset); err != nil {
			return err
		}
		if !utf8.RuneStart(b[0]) {
			return errors.New("the handoff byte offset must start at a UTF-8 boundary")
		}
	}
	return nil
}

// ReadHandoffPage seeks to a bounded byte range and reserves the complete JSON
// metadata before returning text. Its next offset never clips a UTF-8 scalar.
func ReadHandoffPage(ctx context.Context, f io.ReaderAt, total, offset int64, length int) (HandoffPage, error) {
	p := HandoffPage{Export: "full", Offset: offset, NextOffset: offset, TotalBytes: total, EOF: offset == total}
	if length < 1 || length > HandoffPageBytes {
		return p, errors.New("handoff length must be between 1 and 16384 bytes")
	}
	if err := handoffOffset(ctx, f, total, offset); err != nil {
		return p, err
	}
	n := min(int64(length), total-offset)
	data := make([]byte, int(n))
	if len(data) > 0 {
		if _, err := f.ReadAt(data, offset); err != nil {
			return p, err
		}
	}
	for len(data) > 0 && !utf8.Valid(data) {
		data = data[:len(data)-1]
	}
	low, high := 0, len(data)
	for low < high {
		mid := (low + high + 1) / 2
		end := mid
		for end > 0 && !utf8.Valid(data[:end]) {
			end--
		}
		p.Text = string(data[:end])
		p.NextOffset = offset + int64(end)
		p.EOF = p.NextOffset == total
		p.Truncated = !p.EOF
		if handoffFits(p) {
			low = mid
		} else {
			high = mid - 1
		}
	}
	for low > 0 && !utf8.Valid(data[:low]) {
		low--
	}
	p.Text = string(data[:low])
	p.NextOffset = offset + int64(low)
	p.EOF = p.NextOffset == total
	p.Truncated = !p.EOF
	if !p.EOF && low == 0 {
		return p, errors.New("increase length to include a complete UTF-8 scalar")
	}
	if err := ctx.Err(); err != nil {
		return HandoffPage{}, err
	}
	return p, nil
}

func handoffSnippet(f io.ReaderAt, total, at int64, query string, contextBytes int) (HandoffMatch, error) {
	start := max(int64(0), at-int64(contextBytes))
	end := min(total, at+int64(len(query)+contextBytes))
	data := make([]byte, int(end-start))
	if _, err := f.ReadAt(data, start); err != nil {
		return HandoffMatch{}, err
	}
	for len(data) > 0 && !utf8.RuneStart(data[0]) {
		data = data[1:]
		start++
	}
	for len(data) > 0 && !utf8.Valid(data) {
		data = data[:len(data)-1]
		end--
	}
	before := int(at - start)
	if n := bytes.LastIndexByte(data[:before], '\n'); n >= 0 {
		data = data[n+1:]
		start += int64(n + 1)
	}
	after := int(at-start) + len(query)
	if n := bytes.IndexByte(data[after:], '\n'); n >= 0 {
		data = data[:after+n]
		end = start + int64(len(data))
	}
	truncated := false
	if start > 0 {
		var b [1]byte
		if _, err := f.ReadAt(b[:], start-1); err != nil {
			return HandoffMatch{}, err
		}
		truncated = b[0] != '\n'
	}
	if end < total {
		var b [1]byte
		if _, err := f.ReadAt(b[:], end); err != nil {
			return HandoffMatch{}, err
		}
		truncated = truncated || b[0] != '\n'
	}
	return HandoffMatch{Offset: start, MatchOffset: at, Text: string(data), Truncated: truncated}, nil
}

// SearchHandoffPage uses a fixed streaming buffer and a bounded literal matcher.
// Each page resumes at the first possible match after the last returned match,
// including overlapping occurrences and matches crossing buffer boundaries.
func SearchHandoffPage(ctx context.Context, f io.ReaderAt, total, offset int64, query string, maxMatches, contextBytes int) (HandoffPage, error) {
	p := HandoffPage{Export: "full", Offset: offset, NextOffset: offset, TotalBytes: total, EOF: offset == total}
	if len(query) < 1 || len(query) > 512 || !utf8.ValidString(query) || maxMatches < 1 || maxMatches > 20 || contextBytes < 0 || contextBytes > 256 {
		return p, errors.New("invalid bounded literal handoff search")
	}
	if err := handoffOffset(ctx, f, total, offset); err != nil {
		return p, err
	}
	prefix := make([]int, len(query))
	for i, j := 1, 0; i < len(query); i++ {
		for j > 0 && query[i] != query[j] {
			j = prefix[j-1]
		}
		if query[i] == query[j] {
			j++
		}
		prefix[i] = j
	}
	reader := io.NewSectionReader(f, offset, total-offset)
	buffer := make([]byte, 32768)
	position, matched := offset, 0
	_, advance := utf8.DecodeRuneInString(query)
	for {
		if err := ctx.Err(); err != nil {
			return HandoffPage{}, err
		}
		n, err := reader.Read(buffer)
		for _, b := range buffer[:n] {
			for matched > 0 && b != query[matched] {
				matched = prefix[matched-1]
			}
			if b == query[matched] {
				matched++
			}
			if matched == len(query) {
				at := position - int64(len(query)) + 1
				item, e := handoffSnippet(f, total, at, query, contextBytes)
				if e != nil {
					return HandoffPage{}, e
				}
				candidate := p
				candidate.Matches = append(append([]HandoffMatch(nil), p.Matches...), item)
				candidate.NextOffset = at + int64(advance)
				candidate.EOF = candidate.NextOffset == total
				candidate.Truncated = !candidate.EOF
				if !handoffFits(candidate) {
					p.NextOffset = at
					p.EOF = false
					p.Truncated = true
					return p, nil
				}
				p = candidate
				if len(p.Matches) == maxMatches {
					if e := ctx.Err(); e != nil {
						return HandoffPage{}, e
					}
					return p, nil
				}
				matched = prefix[matched-1]
			}
			position++
		}
		if err == io.EOF {
			p.NextOffset = total
			p.EOF = true
			p.Truncated = false
			return p, ctx.Err()
		}
		if err != nil {
			return HandoffPage{}, err
		}
	}
}
