package sessionhost

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"studio/internal/acp"
	"testing"
)

func TestFoundationReadPermissionPresentationAndPathForms(t *testing.T) {
	for _, mode := range []string{"title", "path", "both"} {
		t.Run(mode, func(t *testing.T) {
			if runtime.GOOS != "windows" && mode != "title" {
				t.Skip("Windows path representation control")
			}
			h, _, _, end := permissionContextFixture(t)
			defer end()
			path := "C:/scratch/current-export.md"
			title := "Read " + path + " (1 - 200)"
			u, _ := json.Marshal(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "read-form", "name": "Read", "kind": "read", "title": title, "locations": []map[string]string{{"path": path}}, "rawInput": map[string]any{"file_path": path, "limit": 200}})
			h.NotifySessionUpdate("native", u)
			requestPath, requestTitle := path, title
			if mode != "title" {
				requestPath = `c:\scratch\current-export.md`
			}
			if mode != "path" {
				requestTitle = "A provider-specific permission heading"
			}
			input := map[string]any{"file_path": requestPath, "limit": 200}
			request, _ := json.Marshal(map[string]any{"sessionId": "native", "toolCall": map[string]any{"toolCallId": "read-form", "title": requestTitle, "rawInput": input}})
			var got map[string]any
			h.host.AskPermission = func(_ context.Context, _ string, raw json.RawMessage, _ []acp.PermissionOption) (string, bool) {
				json.Unmarshal(raw, &got)
				return "", false
			}
			h.Request(t.Context(), "session/request_permission", request)
			if got["name"] != "Read" || got["kind"] != "read" {
				t.Fatal("current structured Read discriminator was lost", got)
			}
			if got["title"] != requestTitle || got["rawInput"].(map[string]any)["file_path"] != requestPath {
				t.Fatal("explicit permission fields changed")
			}
		})
	}
}

func TestPermissionFilesystemKeyPreservesConfinement(t *testing.T) {
	root := t.TempDir()
	current := filepath.Join(root, "current.md")
	if !samePermissionPath(current, current) {
		t.Fatal("absolute current file did not correlate")
	}
	for _, path := range []string{filepath.Join(root, "old.md"), filepath.Join(root, "alias", "current.md"), root + string(filepath.Separator) + ".." + string(filepath.Separator) + filepath.Base(root) + string(filepath.Separator) + "current.md", "file:///" + filepath.ToSlash(current), filepath.Join(root, "*.md"), "relative.md"} {
		if samePermissionPath(current, path) {
			t.Fatal("non-current or aliased path correlated", path)
		}
	}
	if runtime.GOOS == "windows" {
		if !samePermissionPath(current, strings.ToUpper(filepath.ToSlash(current))) {
			t.Fatal("Windows case/separator forms differ")
		}
		if key, ok := permissionFilesystemKey(current); !ok || !strings.HasPrefix(key, "file:///") || strings.Contains(key, `\`) {
			t.Fatal("invalid canonical URI form")
		}
	}
}
