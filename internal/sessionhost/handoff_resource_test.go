package sessionhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"studio/internal/agents"
	"studio/internal/layout"
	"studio/internal/providers"
)

func TestResourceBriefEncodedBoundAndOrder(t *testing.T) {
	for _, huge := range []string{strings.Repeat("a", 1<<20), strings.Repeat("\"\\\n😀", 50000)} {
		history := []ConversationMessage{{Role: "you", Text: huge}, {Role: "agent", Text: "old answer"}, {Role: "you", Text: "middle request"}, {Role: "agent", Text: "middle answer"}, {Role: "you", Text: "latest request"}, {Role: "agent", Text: "latest answer"}}
		brief := ResourceBrief(history)
		if !utf8.ValidString(brief) || encodedBriefBytes(brief) > ResourceBriefBytes || !strings.HasSuffix(brief, historyResourceInstruction) {
			t.Fatal("invalid brief boundary")
		}
		if strings.Index(brief, "latest request") > strings.Index(brief, "middle request") || strings.Index(brief, "latest request") > strings.Index(brief, "latest answer") {
			t.Fatal("turn order changed")
		}
	}
	if len(ResourceBrief(nil)) == 0 {
		t.Fatal("empty history lost the fixed instruction")
	}
	brief := ResourceBrief([]ConversationMessage{{Role: "you", Text: "opening"}, {Role: "you", Text: strings.Repeat("large latest", 100000)}})
	if encodedBriefBytes(brief) > ResourceBriefBytes || !strings.Contains(brief, "opening") {
		t.Fatal("large turn refused or overflowed")
	}
}

func TestResourceMarkdownDeterministicSaveHistoryStructure(t *testing.T) {
	history := []ConversationMessage{{Role: "you", Text: "first\nexact"}, {Role: "agent", Provider: "antigravity", Text: "last"}, {Role: "delivered", Text: "decision", Delivered: &DeliveredMessage{From: "Reviewer", Workspace: "invented", Time: "2026-12-02T10:50:00+08:00"}}}
	var out bytes.Buffer
	if err := RenderHistoryMarkdown(&out, "Invented title", "", history, providers.Name); err != nil {
		t.Fatal(err)
	}
	want := "# Invented title\n\nSaved conversation history\n\n## You\n\nfirst\nexact\n\n## Antigravity\n\nlast\n\n## Message from Reviewer (workspace invented), sent 2026-12-02T10:50:00+08:00\n\ndecision\n"
	if out.String() != want {
		t.Fatalf("Markdown changed:\n%q", out.String())
	}
}

func TestResourceLargeExportIntegrityURIAndErasure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "invented space 😀")
	text := "EARLY_DECISION=harbor\n" + strings.Repeat("invented history\n", 2<<20) + "LATE_DECISION=amber"
	r, err := writeHistoryResource(dir, "Invented", "", []ConversationMessage{{Role: "you", Text: text}}, providers.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer r.release()
	link, err := validateHistoryResource(dir, r)
	if err != nil || link.Type != "resource_link" || !strings.Contains(link.URI, "%20") || strings.Contains(link.URI, " ") {
		t.Fatalf("link %+v: %v", link, err)
	}
	p, _ := historyResourcePath(dir, r)
	b, err := os.ReadFile(p)
	if err != nil || !bytes.Contains(b, []byte(text)) {
		t.Fatal("incomplete export", err)
	}
	tr := &Transcript{SessionID: "child", Provider: "antigravity", Complete: true, HandoffResource: r}
	if err = WriteTranscript(dir, tr); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadTranscript(dir, "child")
	if err != nil || loaded.HandoffResource.Name != r.Name {
		t.Fatal("restart lost resource", err)
	}
	tr.Deleted = true
	if err = WriteTranscript(dir, tr); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("erasure retained export", err)
	}
	if err = WriteTranscript(dir, tr); err != nil {
		t.Fatal("erasure retry", err)
	}
}

func TestResourceRejectChangedAndUnownedFile(t *testing.T) {
	dir := t.TempDir()
	r, err := writeHistoryResource(dir, "Title", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.release()
	p, _ := historyResourcePath(dir, r)
	if err = os.WriteFile(p, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = validateHistoryResource(dir, r); err == nil {
		t.Fatal("changed file accepted")
	}
	for _, name := range []string{"../manual.md", "saved-chat-manual.md", "continuation-x.md:other", "C:/outside/continuation-x.md"} {
		if _, err = historyResourcePath(dir, &HistoryResource{Name: name}); err == nil {
			t.Fatal("unowned path accepted", name)
		}
	}
}

func resourceFixture(t *testing.T) (*Continuations, *Conversation, *Transcript) {
	c, s, tr := confirmationFixtureSize(t, 3)
	workspace := filepath.Join(c.host.StateDir(), "workspace")
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	s.identity.Cwd = workspace
	tr.Workspace = workspace
	tr.Messages = []ConversationMessage{{Role: "you", Text: "opening decision harbor"}, {Role: "agent", Text: strings.Repeat("invented history\n", 40000)}, {Role: "you", Text: "latest decision amber"}}
	if err := WriteTranscript(c.host.StateDir(), tr); err != nil {
		t.Fatal(err)
	}
	c.host.Formatter.Digest = func(string, []string, int) (string, int, bool) {
		t.Fatal("resource switch called a judge")
		return "", 0, false
	}
	c.host.ProviderName = providers.Name
	c.host.RenameSession = func(string, string) (map[string]string, error) { return nil, nil }
	return c, s, tr
}

func TestResourceExportPreservesProtectedStateReadPolicy(t *testing.T) {
	dir := t.TempDir()
	r, err := writeHistoryResource(dir, "Title", "", []ConversationMessage{{Role: "you", Text: "invented"}}, providers.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer r.release()
	p, _ := historyResourcePath(dir, r)
	_, err = agents.ReadTextFile(context.Background(), layout.Layout{State: dir}, p, nil, nil, nil)
	var protected *agents.ProtectedReadError
	if !errors.As(err, &protected) {
		t.Fatalf("state export gained ACP read authority: %v", err)
	}
}

func TestResourceContinuationSwitchRecoveryAndCompaction(t *testing.T) {
	for _, mode := range []string{"switch", "recovery", "compaction"} {
		t.Run(mode, func(t *testing.T) {
			c, s, tr := resourceFixture(t)
			if mode == "compaction" {
				s.identity.Provider = "antigravity"
				tr.Provider = "antigravity"
				if err := WriteTranscript(c.host.StateDir(), tr); err != nil {
					t.Fatal(err)
				}
			}
			original, _ := os.ReadFile(TranscriptPath(c.host.StateDir(), s.ID()))
			var result SessionContinuationResult
			var err error
			switch mode {
			case "recovery":
				c.stateMu.Lock()
				c.runtime.RemoveConversationLocked(s.ID())
				c.stateMu.Unlock()
				p, e := c.PreviewRecovery(s.ID(), "antigravity")
				if e != nil {
					t.Fatal(e)
				}
				result, err = c.Recover(s.ID(), "antigravity", p.Revision)
			case "compaction":
				result, err = c.Compact(s)
			default:
				p, e := c.PreviewSession(s.ID(), "antigravity")
				if e != nil {
					t.Fatal(e)
				}
				result, err = c.ContinueSession(s.ID(), "antigravity", p.Revision)
			}
			if err != nil {
				t.Fatal(err)
			}
			next := c.host.Session(result.Session.ID)
			blocks, err := c.PendingBlocks(next)
			if err != nil || len(blocks) != 2 || blocks[1].Type != "resource_link" || encodedBriefBytes(blocks[0].Text) > ResourceBriefBytes {
				t.Fatalf("blocks %+v: %v", blocks, err)
			}
			if _, err = c.PendingContext(next); err == nil {
				t.Fatal("inline fallback allowed")
			}
			child, err := ReadTranscript(c.host.StateDir(), next.ID())
			if err != nil {
				t.Fatal(err)
			}
			p, _ := historyResourcePath(c.host.StateDir(), child.HandoffResource)
			full, err := os.ReadFile(p)
			if err != nil || !bytes.Contains(full, []byte(tr.Messages[1].Text)) {
				t.Fatal("full history missing", err)
			}
			again, err := c.PendingBlocks(next)
			if err != nil {
				t.Fatal(err)
			}
			a, _ := json.Marshal(blocks)
			b, _ := json.Marshal(again)
			if !bytes.Equal(a, b) {
				t.Fatal("retry changed resource")
			}
			after, _ := os.ReadFile(TranscriptPath(c.host.StateDir(), s.ID()))
			if !bytes.Equal(original, after) {
				t.Fatal("source changed")
			}
		})
	}
}

func TestResourceLegacyPendingConversionAndRestart(t *testing.T) {
	c, s, _ := resourceFixture(t)
	s.identity.Provider = "antigravity"
	tr := &Transcript{SessionID: s.ID(), Provider: "antigravity", Workspace: s.Cwd(), Complete: true, ParentSessionID: "parent", PendingHandoff: true, Handoff: strings.Repeat("old inline", 50000), ParentHistory: []ConversationMessage{{Role: "you", Text: "complete parent"}}}
	s.HistoryRestoreSavedLocked(tr)
	if err := WriteTranscript(c.host.StateDir(), tr); err != nil {
		t.Fatal(err)
	}
	blocks, err := c.PendingBlocks(s)
	if err != nil || len(blocks) != 2 {
		t.Fatal("conversion", err)
	}
	stored, err := ReadTranscript(c.host.StateDir(), s.ID())
	if err != nil {
		t.Fatal(err)
	}
	s.HistoryRestoreSavedLocked(stored)
	again, err := c.PendingBlocks(s)
	if err != nil || blocks[1].URI != again[1].URI {
		t.Fatal("restart", err)
	}
	if strings.Contains(blocks[0].Text, "old inline") {
		t.Fatal("legacy inline leaked")
	}
}

func TestResourceRejectedAllocationKeepsSourceAndCleansExport(t *testing.T) {
	c, s, _ := resourceFixture(t)
	c.host.NewSession = func(string, string, string) (Info, error) {
		return Info{}, &AllocationNotCreatedError{Err: errors.New("invented failure")}
	}
	p, err := c.PreviewSession(s.ID(), "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(TranscriptPath(c.host.StateDir(), s.ID()))
	if _, err = c.ContinueSession(s.ID(), "antigravity", p.Revision); err == nil {
		t.Fatal("failure lost")
	}
	files, _ := filepath.Glob(filepath.Join(c.host.StateDir(), "history-exports", "continuation-*.md"))
	if len(files) != 0 {
		t.Fatal("failed operation retained export")
	}
	after, _ := os.ReadFile(TranscriptPath(c.host.StateDir(), s.ID()))
	if !bytes.Equal(before, after) {
		t.Fatal("source changed")
	}
}

func TestResourceStrategyOnlyDeclaredProvider(t *testing.T) {
	for id := range providers.Registry {
		if resourceStrategy(id) != (id == "antigravity") {
			t.Fatal("provider strategy changed", id)
		}
	}
}

func TestResourceOwnershipReclaimsInterruptedAndRetainsCommitted(t *testing.T) {
	dir := t.TempDir()
	r, err := writeHistoryResource(dir, "Title", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := historyResourcePath(dir, r)
	if err = reclaimHistoryResources(dir); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(p); err != nil {
		t.Fatal("active operation reclaimed", err)
	}
	if err = r.release(); err != nil {
		t.Fatal(err)
	}
	if err = reclaimHistoryResources(dir); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("interrupted operation retained", err)
	}
	r, err = writeHistoryResource(dir, "Title", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.assign("child"); err != nil {
		t.Fatal(err)
	}
	if err = WriteTranscript(dir, &Transcript{SessionID: "child", Complete: true, HandoffResource: r}); err != nil {
		t.Fatal(err)
	}
	if err = r.release(); err != nil {
		t.Fatal(err)
	}
	if err = reclaimHistoryResources(dir); err != nil {
		t.Fatal(err)
	}
	if _, err = validateHistoryResource(dir, r); err != nil {
		t.Fatal("committed operation reclaimed", err)
	}
	if err = WriteTranscript(dir, &Transcript{SessionID: "child", Deleted: true}); err != nil {
		t.Fatal(err)
	}
	if err = reclaimHistoryResources(dir); err != nil {
		t.Fatal(err)
	}
	manual := filepath.Join(dir, "history-exports", "saved-chat-manual.md")
	if err = os.WriteFile(manual, []byte("manual"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = reclaimHistoryResources(dir); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(manual); err != nil {
		t.Fatal("manual export removed", err)
	}
}

func TestResourceRetryAfterRejectedAllocation(t *testing.T) {
	c, s, _ := resourceFixture(t)
	start := c.host.NewSession
	c.host.NewSession = func(string, string, string) (Info, error) {
		return Info{}, &AllocationNotCreatedError{Err: errors.New("first start refused")}
	}
	p, err := c.PreviewSession(s.ID(), "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.ContinueSession(s.ID(), "antigravity", p.Revision); err == nil {
		t.Fatal("expected rejected allocation")
	}
	c.host.NewSession = start
	p, err = c.PreviewSession(s.ID(), "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	result, err := c.ContinueSession(s.ID(), "antigravity", p.Revision)
	if err != nil {
		t.Fatal("retry", err)
	}
	blocks, err := c.PendingBlocks(c.host.Session(result.Session.ID))
	if err != nil || len(blocks) != 2 {
		t.Fatal("retry resource", err)
	}
}

func TestResourceBriefExactEncodedBoundary(t *testing.T) {
	history := []ConversationMessage{{Role: "you", Text: strings.Repeat("o", 65536)}, {Role: "you", Text: ""}}
	base := encodedBriefBytes(ResourceBrief(history))
	history[1].Text = strings.Repeat("x", ResourceBriefBytes-base)
	brief := ResourceBrief(history)
	if encodedBriefBytes(brief) != ResourceBriefBytes {
		t.Fatalf("boundary=%d", encodedBriefBytes(brief))
	}
	history[1].Text += "x"
	brief = ResourceBrief(history)
	if encodedBriefBytes(brief) > ResourceBriefBytes || strings.Contains(brief, strings.Repeat("x", 100)) {
		t.Fatal("oversized whole turn partially retained")
	}
}

func TestResourceSourceChangeAndExportFailureBeforeTransfer(t *testing.T) {
	for _, mode := range []string{"source-change", "export-failure"} {
		t.Run(mode, func(t *testing.T) {
			c, s, tr := resourceFixture(t)
			before, _ := os.ReadFile(TranscriptPath(c.host.StateDir(), s.ID()))
			start := c.host.NewSession
			allocated := false
			c.host.NewSession = func(ws, provider, adopt string) (Info, error) {
				allocated = true
				info, err := start(ws, provider, adopt)
				if err == nil && mode == "source-change" {
					tr.Messages[0].Text = "changed"
					err = WriteTranscript(c.host.StateDir(), tr)
				}
				return info, err
			}
			if mode == "export-failure" {
				if err := os.WriteFile(filepath.Join(c.host.StateDir(), "history-exports"), []byte("not a directory"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			p, err := c.PreviewSession(s.ID(), "antigravity")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = c.ContinueSession(s.ID(), "antigravity", p.Revision); err == nil {
				t.Fatal("expected failure")
			}
			if mode == "export-failure" {
				if allocated {
					t.Fatal("allocated before export succeeded")
				}
				after, _ := os.ReadFile(TranscriptPath(c.host.StateDir(), s.ID()))
				if !bytes.Equal(before, after) {
					t.Fatal("failed export changed source")
				}
			} else {
				files, _ := filepath.Glob(filepath.Join(c.host.StateDir(), "history-exports", "continuation-*.md"))
				if len(files) != 0 {
					t.Fatal("revision failure leaked prepared export")
				}
			}
		})
	}
}
