package sessionhost

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"studio/internal/acp"
	"studio/internal/filelock"
	"studio/internal/providers"
	"studio/internal/statefile"
)

const ResourceBriefBytes = 16 << 10
const historyResourceInstruction = "The complete history of this chat is in the attached file. Read it before acting on anything that depends on earlier context."

// HistoryResource is owned by the transcript containing it. Name is a basename
// under history-exports, never a caller-selected path.
type HistoryResource struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	lease  *os.File
}

func copyHistoryResource(r *HistoryResource) *HistoryResource {
	if r == nil {
		return nil
	}
	return &HistoryResource{Name: r.Name, SHA256: r.SHA256, Bytes: r.Bytes}
}

type historyResourceOwner struct {
	Target  string `json:"target,omitempty"`
	Retired bool   `json:"retired,omitempty"`
}

func writeResourceOwner(f *os.File, owner historyResourceOwner) error {
	data, err := json.Marshal(owner)
	if err != nil {
		return err
	}
	// The lock file keeps its identity while the existing state-file journal
	// recovers interrupted receipt publication in a separate data file.
	return statefile.Write(f.Name()+".json", data)
}

func (r *HistoryResource) release() error {
	if r == nil || r.lease == nil {
		return nil
	}
	f := r.lease
	r.lease = nil
	return errors.Join(filelock.Unlock(f), f.Close())
}

func (r *HistoryResource) assign(target string) error {
	if r.lease == nil {
		return errors.New("the saved history export has no operation owner")
	}
	return writeResourceOwner(r.lease, historyResourceOwner{Target: target})
}

// An OS lock distinguishes an operation still running in another process from
// an interrupted operation. Durable owners allow cleanup without age cutoffs or
// scanning the contents of unrelated transcripts. Lock files are never removed.
func reclaimHistoryResources(dir string) error {
	root := filepath.Join(dir, "history-exports")
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "continuation-") || !strings.HasSuffix(name, ".owner") {
			continue
		}
		f, err := os.OpenFile(filepath.Join(root, name), os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		locked, err := filelock.TryLock(f)
		if err != nil {
			f.Close()
			return err
		}
		if !locked {
			f.Close()
			continue
		}
		err = func() error {
			defer f.Close()
			defer filelock.Unlock(f)
			var owner historyResourceOwner
			data, err := statefile.Read(f.Name() + ".json")
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err == nil {
				if err = json.Unmarshal(data, &owner); err != nil {
					return fmt.Errorf("read saved history ownership: %w", err)
				}
			}
			if owner.Retired {
				return nil
			}
			resource := &HistoryResource{Name: strings.TrimSuffix(name, ".owner") + ".md"}
			if owner.Target != "" {
				if _, err := os.Stat(TranscriptPath(dir, owner.Target)); err == nil {
					tr, err := ReadTranscript(dir, owner.Target)
					if err != nil {
						return err
					}
					if !tr.Deleted && tr.HandoffResource != nil && tr.HandoffResource.Name == resource.Name {
						return nil
					}
				} else if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			p, err := historyResourcePath(dir, resource)
			if err != nil {
				return err
			}
			if err = os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return writeResourceOwner(f, historyResourceOwner{Retired: true})
		}()
		if err != nil {
			return err
		}
	}
	return nil
}

func resourceStrategy(provider string) bool { return providers.For(provider).ResourceHandoff }

func encodedBriefBytes(text string) int {
	b, _ := json.Marshal(acp.ContentBlock{Type: "text", Text: text})
	return len(b)
}

// ResourceBrief selects whole recent turns in reverse turn order. Within each
// retained turn the original message order and text are preserved.
func ResourceBrief(history []ConversationMessage) string {
	opening := "Opening task statement is unavailable."
	for _, m := range history {
		if m.Role == "you" || m.Role == "delivered" {
			opening = m.Text
			break
		}
	}
	// Reserve most of the brief for recent turns and the fixed instruction.
	if len(opening) > 4<<10 || encodedBriefBytes(opening) > 4<<10 {
		lo, hi := 0, min(len(opening), 4<<10)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if encodedBriefBytes(opening[:mid]) <= (4<<10)-64 {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		for lo > 0 && !utf8.ValidString(opening[:lo]) {
			lo--
		}
		opening = opening[:lo] + "\n[Opening task excerpt.]"
	}
	brief := ContinuationContextHeading + "Opening task:\n" + opening
	ending := "\n\n" + historyResourceInstruction
	var starts []int
	for i, m := range history {
		if m.Role == "you" || m.Role == "delivered" || len(starts) == 0 {
			starts = append(starts, i)
		}
	}
	end := len(history)
	for i := len(starts) - 1; i >= 0; i-- {
		var turn strings.Builder
		turn.WriteString("\n\nRecent turn:\n")
		oversized := false
		for _, m := range history[starts[i]:end] {
			if len(m.Text)+len(m.Role)+turn.Len() > ResourceBriefBytes {
				oversized = true
				break
			}
			fmt.Fprintf(&turn, "\n## %s\n\n%s\n", m.Role, m.Text)
		}
		if oversized {
			break
		}
		candidate := brief + turn.String()
		if encodedBriefBytes(candidate+ending) > ResourceBriefBytes {
			break
		}
		brief = candidate
		end = starts[i]
	}
	return brief + ending
}

// RenderHistoryMarkdown preserves Save History's heading/blank-line/text
// structure. Handoff timestamps use RFC3339Nano, the ISO 8601 offset form.
func RenderHistoryMarkdown(w io.Writer, title, warning string, history []ConversationMessage, providerName func(string) string) error {
	if warning == "" {
		warning = "Saved conversation history"
	}
	if _, err := fmt.Fprintf(w, "# %s\n\n%s\n", title, warning); err != nil {
		return err
	}
	for _, m := range history {
		if err := RenderHistoryMarkdownMessage(w, m, providerName, func(w io.Writer) error { _, err := io.WriteString(w, m.Text); return err }); err != nil {
			return err
		}
	}
	return nil
}

// RenderHistoryMarkdownMessage shares the saved-history format with chunked stores.
// writeText streams the body and must not retain the complete message.
func RenderHistoryMarkdownMessage(w io.Writer, m ConversationMessage, providerName func(string) string, writeText func(io.Writer) error) error {
	heading := m.Role
	switch m.Role {
	case "you":
		heading = "You"
	case "agent":
		heading = "Agent"
		if providerName != nil {
			if name := providerName(m.Provider); name != "" {
				heading = name
			}
		}
	case "delivered":
		d := m.Delivered
		if d != nil {
			from := d.From
			if d.Workspace != "" {
				from += " (workspace " + d.Workspace + ")"
			}
			heading = "Message from " + from
			switch d.Kind {
			case "result":
				heading = "Reply from " + from
			case "release":
				heading = "Release notice from " + from
			case "verdict":
				heading = "Verdict from " + from
			}
			if d.AnswerOrigin != nil {
				heading = "Answer from " + from + " in Decisions"
			}
			if at, err := time.Parse(time.RFC3339Nano, d.Time); err == nil {
				heading += ", sent " + at.Format(time.RFC3339Nano)
			}
		} else {
			heading = "Message from "
		}
	}
	if _, err := fmt.Fprintf(w, "\n## %s\n\n", heading); err != nil {
		return err
	}
	if err := writeText(w); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func writeHistoryResource(dir, title, warning string, history []ConversationMessage, providerName func(string) string) (resource *HistoryResource, err error) {
	root := filepath.Join(dir, "history-exports")
	if err = statefile.Directory(root); err != nil {
		return nil, err
	}
	if err = reclaimHistoryResources(dir); err != nil {
		return nil, err
	}
	owner, err := os.CreateTemp(root, "continuation-*.owner")
	if err != nil {
		return nil, err
	}
	locked, err := filelock.TryLock(owner)
	if err != nil || !locked {
		owner.Close()
		return nil, errors.Join(err, errors.New("could not own the saved history export"))
	}
	keepLease := false
	defer func() {
		if !keepLease {
			_ = filelock.Unlock(owner)
			_ = owner.Close()
		}
	}()
	if err = writeResourceOwner(owner, historyResourceOwner{}); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(strings.TrimSuffix(owner.Name(), ".owner")+".md", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	defer func() {
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			keepLease = false
			_ = os.Remove(f.Name())
			resource = nil
		}
	}()
	hash := sha256.New()
	w := bufio.NewWriterSize(io.MultiWriter(f, hash), 64<<10)
	if err = RenderHistoryMarkdown(w, title, warning, history, providerName); err != nil {
		return nil, err
	}
	if err = w.Flush(); err != nil {
		return nil, err
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	keepLease = true
	return &HistoryResource{Name: filepath.Base(f.Name()), SHA256: hex.EncodeToString(hash.Sum(nil)), Bytes: info.Size(), lease: owner}, nil
}

func historyResourcePath(dir string, r *HistoryResource) (string, error) {
	if r == nil || filepath.Base(r.Name) != r.Name || !strings.HasPrefix(r.Name, "continuation-") || filepath.Ext(r.Name) != ".md" || strings.ContainsAny(r.Name, "/\\:") {
		return "", errors.New("the saved history resource is invalid")
	}
	return filepath.Join(dir, "history-exports", r.Name), nil
}

func validateHistoryResource(dir string, r *HistoryResource) (acp.ContentBlock, error) {
	p, err := historyResourcePath(dir, r)
	if err != nil {
		return acp.ContentBlock{}, err
	}
	// Resolve links before opening so a changed file cannot redirect this read
	// outside the configured export root. Hash validation detects replacements.
	root, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return acp.ContentBlock{}, err
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil || filepath.Clean(filepath.Dir(resolved)) != filepath.Clean(root) {
		return acp.ContentBlock{}, errors.New("the saved history resource is unavailable")
	}
	f, err := os.Open(resolved)
	if err != nil {
		return acp.ContentBlock{}, err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, f)
	if err != nil {
		return acp.ContentBlock{}, err
	}
	if n != r.Bytes || hex.EncodeToString(hash.Sum(nil)) != r.SHA256 {
		return acp.ContentBlock{}, errors.New("the saved history resource changed")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return acp.ContentBlock{}, err
	}
	path := filepath.ToSlash(abs)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	return acp.ContentBlock{Type: "resource_link", URI: u.String(), Name: r.Name, MimeType: "text/markdown"}, nil
}

func removeHistoryResource(dir string, r *HistoryResource) error {
	p, err := historyResourcePath(dir, r)
	if err != nil {
		return err
	}
	if err = os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if r.lease != nil {
		return writeResourceOwner(r.lease, historyResourceOwner{Retired: true})
	}
	owner, err := os.OpenFile(strings.TrimSuffix(p, ".md")+".owner", os.O_RDWR, 0600)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer owner.Close()
	locked, err := filelock.TryLock(owner)
	if err != nil {
		return err
	}
	if !locked {
		return errors.New("the saved history export is still owned by a running operation")
	}
	defer filelock.Unlock(owner)
	return writeResourceOwner(owner, historyResourceOwner{Retired: true})
}

// PendingBlocks also converts old inline handoffs before they can reach the
// resource provider. The durable child owns the file before prompt submission.
func (c *Continuations) PendingBlocks(s *Conversation) ([]acp.ContentBlock, error) {
	if !resourceStrategy(s.Provider()) {
		text, err := c.PendingContext(s)
		if err != nil || text == "" {
			return nil, err
		}
		return []acp.ContentBlock{{Type: "text", Text: text}}, nil
	}
	release, err := s.AcquireHistory()
	if err != nil {
		return nil, err
	}
	defer release()
	c.mu.Lock()
	defer c.mu.Unlock()
	tr := s.history.SavedLocked()
	if s.history.err != nil {
		return nil, s.history.err
	}
	if tr == nil || !tr.PendingHandoff {
		return nil, nil
	}
	dir := c.host.StateDir()
	if tr.HandoffResource == nil {
		if tr.ParentSessionID != "" && tr.ParentHistory == nil {
			return nil, errors.New("the saved continuation history is incomplete")
		}
		history := visibleCaptureHistory(tr.ParentHistory)
		r, err := writeHistoryResource(dir, "Saved conversation", "", history, c.host.ProviderName)
		if err != nil {
			return nil, err
		}
		brief := ResourceBrief(history)
		defer r.release()
		if err = r.assign(s.ID()); err != nil {
			_ = removeHistoryResource(dir, r)
			return nil, err
		}
		if err = s.history.setHandoffResourceLocked(dir, brief, r); err != nil {
			_ = removeHistoryResource(dir, r)
			return nil, err
		}
		tr.Handoff, tr.HandoffResource = brief, r
	}
	if encodedBriefBytes(tr.Handoff) > ResourceBriefBytes || !strings.HasSuffix(tr.Handoff, historyResourceInstruction) {
		return nil, errors.New("the saved provider handoff is invalid")
	}
	link, err := validateHistoryResource(dir, tr.HandoffResource)
	if err != nil {
		return nil, err
	}
	return []acp.ContentBlock{{Type: "text", Text: tr.Handoff}, link}, nil
}
