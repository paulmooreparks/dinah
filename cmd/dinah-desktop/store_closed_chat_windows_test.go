package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"studio/internal/acp"
	"studio/internal/taskhost"
)

// A task can be aimed at a closed stored chat whose workspace is reached
// through another form of its path, here a junction. The workspace's path is
// resolved to the real folder, and the chat's stored path must be too. On
// 9 December 2026 the hosted Windows runner refused such a task, because its
// temporary folder's path has a short-name form.
func TestATaskCanTargetAClosedStoredChatThroughAJunction(t *testing.T) {
	real := t.TempDir()
	junction := filepath.Join(t.TempDir(), "workspace-junction")
	cmd := exec.Command("pwsh", "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop'; New-Item -ItemType Junction -Path $env:STORE_TEST_LINK -Target $env:STORE_TEST_TARGET | Out-Null`)
	cmd.Env = append(os.Environ(), "STORE_TEST_LINK="+junction, "STORE_TEST_TARGET="+real)
	acp.HideWindow(cmd)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create isolated junction: %v: %s", err, b)
	}
	t.Cleanup(func() { _ = os.Remove(junction) })

	a, _, id, workspace := closedStoreChatIn(t, junction)
	a.mu.Lock()
	a.settings.WorkspaceRecords = append(a.settings.WorkspaceRecords, WorkspaceRecord{ID: "invented-task-workspace", ExecutionPath: workspace, PrimarySourceID: "local", Sources: []WorkspaceSource{{ID: "local", Kind: "local-folder", Path: workspace}}})
	a.mu.Unlock()
	if _, err := a.taskTargetRevision(context.Background(), taskhost.Scope{Workspace: "invented-task-workspace"}, taskhost.Permit{Kind: "OpenChat", Target: id, Program: "codex"}); err != nil {
		t.Fatalf("a task aimed at a closed stored chat through a junction was refused: %v", err)
	}
}
