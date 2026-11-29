package sessionhost

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The handle allows attribute queries but refuses a later data-read open.
// CreateFile's access and sharing flags make body reads observable without
// changing a process-wide reader or touching any real conversation.
func denyTranscriptBodyRead(t *testing.T, path string) func() {
	t.Helper()
	wide, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(wide, windows.FILE_READ_DATA, windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		windows.CloseHandle(handle)
		t.Fatalf("metadata stat: %v", err)
	}
	if _, err := os.ReadFile(path); err == nil {
		windows.CloseHandle(handle)
		t.Fatal("fixture did not deny body reads")
	}
	return func() { windows.CloseHandle(handle) }
}

func TestConversationLinksReusesCommittedHeader(t *testing.T) {
	dir := t.TempDir()
	tr := &Transcript{SessionID: "child", Provider: "codex", Workspace: t.TempDir(), ParentSessionID: "parent", Complete: true, Messages: []ConversationMessage{{Role: "agent", Text: strings.Repeat("example", 1<<18)}}}
	if err := WriteTranscript(dir, tr); err != nil {
		t.Fatal(err)
	}
	close := denyTranscriptBodyRead(t, TranscriptPath(dir, tr.SessionID))
	defer close()
	links, heads := ConversationLinks(dir)
	if links["parent"] != "child" || heads["child"] == nil || heads["child"].Workspace != tr.Workspace {
		t.Fatalf("committed metadata reread the body: %+v %+v", links, heads)
	}
	if _, err := ReadTranscript(dir, tr.SessionID); err == nil {
		t.Fatal("full transcript read bypassed validation")
	}
}
