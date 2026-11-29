package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"studio/internal/workspaceops"
)

func TestWorkspaceOperationListShortName(t *testing.T) {
	a := onComputer(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "operation-list-long-directory-name")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	wide, err := windows.UTF16PtrFromString(root)
	if err != nil {
		t.Fatal(err)
	}
	buffer := make([]uint16, 32768)
	n, err := windows.GetShortPathName(wide, &buffer[0], uint32(len(buffer)))
	if err != nil || n == 0 || n >= uint32(len(buffer)) {
		t.Fatalf("GetShortPathNameW: %d %v", n, err)
	}
	short := windows.UTF16ToString(buffer[:n])
	if strings.EqualFold(short, root) {
		t.Skip("the volume did not supply an 8.3 name")
	}
	review, err := a.PlanWorkspaceOperation(WorkspaceOperationRequest{PlanRequest: workspaceops.PlanRequest{Kind: "create", Target: short}, Package: operationPackage(t, 1, "first")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.BeginWorkspaceOperation("short-operation", review.Plan.Digest, review.Actions[0].Token); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{short, root} {
		records, err := a.ListWorkspaceOperations(target)
		if err != nil || len(records) != 1 || records[0].ID != "short-operation" {
			t.Fatalf("list %q: %+v %v", target, records, err)
		}
	}
}
