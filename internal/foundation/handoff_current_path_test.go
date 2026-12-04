package foundation

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSwitchClosingInstructionNamesCurrentExport(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	var closing string
	var resourceURI, resourceName, resourceMime string
	host.Send = func(_ context.Context, d SwitchDelivery) (SwitchSendStatus, error) {
		closing = d.Brief
		resourceURI, resourceName, resourceMime = d.Resource.URI, d.Resource.Name, d.Resource.MimeType
		return SwitchSendAccepted, nil
	}
	result, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture"}, host)
	if err != nil {
		t.Fatal(err)
	}
	quoted, _ := json.Marshal(filepath.ToSlash(result.ExportPath))
	last := closing[strings.LastIndex(closing, "\n\n")+2:]
	if !strings.Contains(last, string(quoted)) || !strings.Contains(last, "file-reading tool") || !strings.Contains(last, "Do not list or search folders") {
		t.Fatal("closing instruction lacks exact current-file guidance")
	}
	u, err := url.Parse(resourceURI)
	if err != nil {
		t.Fatal(err)
	}
	expected := filepath.ToSlash(result.ExportPath)
	if !strings.HasPrefix(expected, "/") {
		expected = "/" + expected
	}
	if u.Scheme != "file" || u.Path != expected || !strings.HasPrefix(resourceURI, "file:///") || resourceName != filepath.Base(result.ExportPath) || resourceMime != "text/markdown" {
		t.Fatal("resource mapping changed")
	}
}

func TestSwitchClosingInstructionReplacesStalePathWithoutRewritingHistory(t *testing.T) {
	s, c, host, _ := switchFixture(t)
	var brief string
	host.Send = func(_ context.Context, d SwitchDelivery) (SwitchSendStatus, error) {
		brief = d.Brief
		return SwitchSendAccepted, nil
	}
	first, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture"}, host)
	if err != nil {
		t.Fatal(err)
	}
	old := "Earlier task used " + filepath.ToSlash(first.ExportPath)
	_, err = s.AppendMessage(t.Context(), MessageInput{ChatID: c.ID, SessionID: first.Attachment.Session.ID, EventID: "old-path", Role: "you", Text: strings.NewReader(old)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Switch(t.Context(), SwitchRequest{ChatID: c.ID, Provider: "fixture"}, host)
	if err != nil {
		t.Fatal(err)
	}
	last := brief[strings.LastIndex(brief, "\n\n")+2:]
	if !strings.Contains(last, filepath.ToSlash(second.ExportPath)) || strings.Contains(last, filepath.ToSlash(first.ExportPath)) || !strings.Contains(brief, old) {
		t.Fatal("current closing path or historical verbatim text was lost")
	}
	if handoffEncoded(brief) > HandoffBriefBytes {
		t.Fatal("encoded budget exceeded")
	}
	f, _, err := s.OpenActiveHandoff(t.Context(), c.ID, second.Attachment.Session.ID, second.Attachment.Chat.Generation, second.ExportPath)
	if err != nil {
		t.Fatal("current exact export read refused", err)
	}
	f.Close()
	for _, denied := range []string{filepath.Dir(second.ExportPath), filepath.Join(filepath.Dir(second.ExportPath), "*.md"), first.ExportPath, "cat " + second.ExportPath} {
		f, _, err := s.OpenActiveHandoff(t.Context(), c.ID, second.Attachment.Session.ID, second.Attachment.Chat.Generation, denied)
		if err == nil {
			f.Close()
			t.Fatal("non-current-file scope accepted", denied)
		}
	}
	for _, boundary := range []string{"Structured read/search requests must be confined to that same file", "Do not list or search folders", "cross-file wildcards", "shell commands"} {
		if !strings.Contains(last, boundary) {
			t.Fatal("closing instruction lost exact-file boundary", boundary)
		}
	}
}

func TestHandoffBriefReservesEntireEscapedCurrentPath(t *testing.T) {
	s, c, _, _ := switchFixture(t)
	for _, exportPath := range []string{
		filepath.Join(t.TempDir(), `with spaces & <markup> "quotes" α😀.md`),
		filepath.Join(t.TempDir(), strings.Repeat("x", 14000)+".md"),
	} {
		brief, err := s.HandoffBrief(t.Context(), c.ID, 1, exportPath)
		if err != nil {
			t.Fatal(err)
		}
		ending, err := handoffClosingInstruction(exportPath)
		if err != nil {
			t.Fatal(err)
		}
		if !utf8.ValidString(brief) || handoffEncoded(brief) > HandoffBriefBytes || !strings.HasSuffix(brief, ending) {
			t.Fatal("complete escaped instruction was truncated or exceeded budget")
		}
		start := strings.Index(ending, "file ") + len("file ")
		finish := strings.Index(ending, ". Read that exact")
		var decoded string
		if json.Unmarshal([]byte(ending[start:finish]), &decoded) != nil || decoded != filepath.ToSlash(filepath.Clean(exportPath)) {
			t.Fatal("current path escaped incorrectly")
		}
	}
	if _, err := s.HandoffBrief(t.Context(), c.ID, 1, filepath.Join(t.TempDir(), strings.Repeat("x", 20000))); err == nil {
		t.Fatal("oversized complete instruction accepted")
	}
	if _, err := s.HandoffBrief(t.Context(), c.ID, 1, "relative.md"); err == nil {
		t.Fatal("relative export path accepted")
	}
}
