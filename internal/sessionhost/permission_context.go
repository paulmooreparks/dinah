package sessionhost

import (
	"bytes"
	"encoding/json"
	"net/url"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// permissionFilesystemKey compares absolute filesystem targets without following
// reparse points, resolving aliases, or decoding a URI into a filesystem path.
func permissionFilesystemKey(path string) (string, bool) {
	if path == "" || strings.ContainsRune(path, 0) || strings.ContainsAny(path, "*?") || !filepath.IsAbs(path) {
		return "", false
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == "." || part == ".." {
			return "", false
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	p := filepath.ToSlash(filepath.Clean(abs))
	if runtime.GOOS == "windows" {
		var folded strings.Builder
		for _, r := range p {
			small := r
			for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
				if next < small {
					small = next
				}
			}
			folded.WriteRune(small)
		}
		p = folded.String()
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String(), true
}

func samePermissionPath(a, b string) bool {
	x, ok := permissionFilesystemKey(a)
	if !ok {
		return false
	}
	y, ok := permissionFilesystemKey(b)
	return ok && x == y
}

const (
	permissionToolCount    = 64
	permissionFieldBytes   = 4096
	permissionContextBytes = 16 << 10
)

type permissionOwner struct {
	handler *Handler
	version uint64
}
type permissionToolContext struct {
	owner permissionOwner
	order []string
	tools map[string]*permissionTool
}
type permissionTool struct {
	fields  map[string]json.RawMessage
	path    string
	invalid bool
}

func (h *Handler) permissionOwner() permissionOwner {
	h.connectionMu.RLock()
	defer h.connectionMu.RUnlock()
	return permissionOwner{h, h.connectionVersion}
}

func (o permissionOwner) acquire() (func(), bool) {
	if o.handler == nil {
		return func() {}, false
	}
	o.handler.connectionMu.RLock()
	if o.version != o.handler.connectionVersion {
		o.handler.connectionMu.RUnlock()
		return func() {}, false
	}
	return o.handler.connectionMu.RUnlock, true
}

func permissionString(raw json.RawMessage) (string, bool) {
	var s string
	if len(raw) > permissionFieldBytes || json.Unmarshal(raw, &s) != nil || !utf8.ValidString(s) {
		return "", false
	}
	return s, true
}
func permissionInputPath(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", true
	}
	var input struct {
		Path     string `json:"path"`
		FilePath string `json:"file_path"`
	}
	if json.Unmarshal(raw, &input) != nil {
		return "", false
	}
	if input.Path != "" && input.FilePath != "" && !samePermissionPath(input.Path, input.FilePath) {
		return "", false
	}
	p := input.Path
	if p == "" {
		p = input.FilePath
	}
	return p, len(p) <= permissionFieldBytes && utf8.ValidString(p)
}
func permissionFields(raw map[string]json.RawMessage) (map[string]json.RawMessage, string, bool) {
	fields := map[string]json.RawMessage{}
	size := 0
	for _, key := range []string{"kind", "name", "title", "locations"} {
		v, ok := raw[key]
		if !ok {
			continue
		}
		if len(v) > permissionContextBytes {
			return nil, "", false
		}
		if key == "locations" {
			var locations []struct {
				Path string `json:"path"`
				Line *int64 `json:"line,omitempty"`
			}
			if json.Unmarshal(v, &locations) != nil || len(locations) > 16 {
				return nil, "", false
			}
			for _, loc := range locations {
				if len(loc.Path) > permissionFieldBytes || !utf8.ValidString(loc.Path) {
					return nil, "", false
				}
			}
		} else if _, valid := permissionString(v); !valid {
			return nil, "", false
		}
		size += len(v)
		fields[key] = append(json.RawMessage(nil), v...)
	}
	p, ok := permissionInputPath(raw["rawInput"])
	if !ok || size+len(p) > permissionContextBytes {
		return nil, "", false
	}
	return fields, p, true
}

// The current prompt owns this bounded projection. It never changes admission
// or permission policy, and it does not retain raw tool input or output.
func (c *Conversation) observePermissionTool(owner permissionOwner, update json.RawMessage) {
	// Decode only retained fields, skipping potentially large tool results.
	var u struct {
		Type      string          `json:"sessionUpdate"`
		ID        string          `json:"toolCallId"`
		Kind      json.RawMessage `json:"kind"`
		Name      json.RawMessage `json:"name"`
		Title     json.RawMessage `json:"title"`
		Locations json.RawMessage `json:"locations"`
		Input     *struct {
			Path     string `json:"path"`
			FilePath string `json:"file_path"`
		} `json:"rawInput"`
	}
	if json.Unmarshal(update, &u) != nil {
		return
	}
	kind, id := u.Type, u.ID
	if (kind != "tool_call" && kind != "tool_call_update") || id == "" || len(id) > 256 {
		return
	}
	raw := map[string]json.RawMessage{}
	for k, v := range map[string]json.RawMessage{"kind": u.Kind, "name": u.Name, "title": u.Title, "locations": u.Locations} {
		if len(v) > 0 {
			raw[k] = v
		}
	}
	// Only bounded path context is retained, never the complete rawInput.
	if u.Input != nil && (len(u.Input.Path) > permissionFieldBytes || len(u.Input.FilePath) > permissionFieldBytes) {
		raw["rawInput"] = json.RawMessage(`false`)
	} else if u.Input != nil {
		raw["rawInput"], _ = json.Marshal(u.Input)
	}
	fields, p, valid := permissionFields(raw)
	release, current := owner.acquire()
	if !current {
		return
	}
	defer release()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.foundationCapture == nil || c.attachment.Load() == nil || !c.promptOutstandingLocked() || !c.activity.OpenLocked() || c.activity.ParkedLocked() {
		return
	}
	state := &c.statusPrompt.permissionTools
	if state.owner != owner {
		*state = permissionToolContext{owner: owner, tools: map[string]*permissionTool{}}
	}
	tool := state.tools[id]
	if tool == nil {
		if kind != "tool_call" {
			return
		}
		if len(state.order) == permissionToolCount {
			delete(state.tools, state.order[0])
			state.order = state.order[1:]
		}
		tool = &permissionTool{fields: map[string]json.RawMessage{}}
		state.tools[id] = tool
		state.order = append(state.order, id)
	} else if kind == "tool_call" {
		tool.invalid = true
	}
	if !valid {
		tool.invalid = true
		return
	}
	for _, key := range []string{"kind", "name"} {
		if previous, exists := tool.fields[key]; exists {
			if next, changed := fields[key]; changed && !samePermissionJSON(previous, next) {
				tool.invalid = true
				return
			}
		}
	}
	if u.Input != nil && tool.path != "" && !samePermissionPath(p, tool.path) {
		tool.invalid = true
		return
	}
	for k, v := range fields {
		tool.fields[k] = v
	}
	if p != "" {
		tool.path = p
	}
	size := len(tool.path)
	for _, v := range tool.fields {
		size += len(v)
	}
	if size > permissionContextBytes {
		tool.invalid = true
		tool.fields = nil
		tool.path = ""
	}
}

func samePermissionJSON(a, b json.RawMessage) bool {
	var x, y any
	dx, dy := json.NewDecoder(bytes.NewReader(a)), json.NewDecoder(bytes.NewReader(b))
	dx.UseNumber()
	dy.UseNumber()
	return dx.Decode(&x) == nil && dy.Decode(&y) == nil && reflect.DeepEqual(x, y)
}

func samePermissionLocations(a, b json.RawMessage) bool {
	var x, y []map[string]json.RawMessage
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil || len(x) != len(y) {
		return false
	}
	for i := range x {
		var px, py string
		if json.Unmarshal(x[i]["path"], &px) != nil || json.Unmarshal(y[i]["path"], &py) != nil || !samePermissionPath(px, py) {
			return false
		}
		delete(x[i], "path")
		delete(y[i], "path")
		ax, _ := json.Marshal(x[i])
		by, _ := json.Marshal(y[i])
		if !samePermissionJSON(ax, by) {
			return false
		}
	}
	return true
}

func (c *Conversation) enrichPermissionTool(owner permissionOwner, request json.RawMessage) json.RawMessage {
	var raw map[string]json.RawMessage
	if json.Unmarshal(request, &raw) != nil {
		return request
	}
	var id string
	if json.Unmarshal(raw["toolCallId"], &id) != nil {
		return request
	}
	release, current := owner.acquire()
	if !current {
		return request
	}
	defer release()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.foundationCapture == nil || !c.promptOutstandingLocked() || !c.activity.OpenLocked() || c.activity.ParkedLocked() {
		return request
	}
	state := &c.statusPrompt.permissionTools
	tool := state.tools[id]
	if state.owner != owner || tool == nil || tool.invalid {
		return request
	}
	p, valid := permissionInputPath(raw["rawInput"])
	if !valid || p != "" && tool.path != "" && !samePermissionPath(p, tool.path) {
		return request
	}
	operation, _ := permissionString(tool.fields["kind"])
	name, _ := permissionString(tool.fields["name"])
	fileOperation := operation == "read" || operation == "search"
	pathCorrelated := fileOperation && name != "" && samePermissionPath(p, tool.path)
	for k, v := range tool.fields {
		if k == "title" && pathCorrelated {
			continue
		}
		if explicit, ok := raw[k]; ok && !samePermissionJSON(explicit, v) {
			if k == "locations" && samePermissionLocations(explicit, v) {
				continue
			}
			return request
		}
	}
	for k, v := range tool.fields {
		if _, ok := raw[k]; !ok {
			raw[k] = v
		}
	}
	if _, ok := raw["locations"]; !ok && tool.path != "" {
		raw["locations"], _ = json.Marshal([]map[string]string{{"path": tool.path}})
	}
	out, err := json.Marshal(raw)
	if err != nil || len(out) > len(request)+permissionContextBytes {
		return request
	}
	return out
}
