package sessionhost

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"studio/internal/acp"
)

func permissionContextFixture(t *testing.T) (*Handler, *Conversation, *Permissions, func()) {
	t.Helper()
	s, capture, _ := foundationReplyFixture(t)
	conn := &lifecycleConnection{}
	s.ActivateNativeAttachment(NativeAttachment{NativeID: "native", ProviderSessionID: "provider-attachment", Generation: 1, Connection: conn})
	p := NewPrompt("invented permission test", nil)
	s.StartTurn(&p)
	end := s.BeginPromptStatus()
	permissions := NewPermissions(PermissionHost{NextKey: func() string { return "permission-test" }, Emit: func(string, any) {}, NoticeQuestion: func(string, string, json.RawMessage) {}})
	h, _, _ := handlerFixture(t)
	h.BindConnection(conn)
	h.host.LookupConversation = func(string) *Conversation { return s }
	h.host.AcquireSession = func(c Connection, native string) (string, func(), bool) {
		if c != conn || native != "native" {
			return "", nil, false
		}
		return s.ID(), s.ReadNativeAttachment(), true
	}
	h.host.RecordConversationUpdate = capture.RecordUpdateLogged
	h.host.Emit = func(_ string, value any) {
		if raw, err := json.Marshal(value); err == nil && strings.Contains(string(raw), "Grep") {
			t.Error("foundation event leaked the original tool report")
		}
	}
	h.host.ResolveRequestChat = func(string) (*Conversation, *SubagentInfo) { return s, nil }
	h.host.AskPermission = func(ctx context.Context, id string, raw json.RawMessage, options []acp.PermissionOption) (string, bool) {
		return permissions.Ask(ctx, id, nil, raw, options)
	}
	return h, s, permissions, end
}

const permissionTestTool = `{"sessionUpdate":"tool_call","toolCallId":"read-1","name":"Grep","kind":"search","title":"Search","locations":[{"path":"C:/scratch/export.md","line":9007199254740993}],"rawInput":{"path":"C:/scratch/export.md"}}`
const permissionTestRequest = `{"toolCallId":"read-1","rawInput":{"path":"C:/scratch/export.md","pattern":"invented","large":9007199254740993}}`

func TestFoundationPermissionContextConflictsAndExplicitInput(t *testing.T) {
	h, s, _, end := permissionContextFixture(t)
	defer end()
	owner := h.permissionOwner()
	s.observePermissionTool(owner, json.RawMessage(permissionTestTool))
	for _, request := range []string{
		`{"toolCallId":"read-1","kind":"execute"}`,
		`{"toolCallId":"read-1","name":"Bash"}`,
		`{"toolCallId":"read-1","title":"Different"}`,
		`{"toolCallId":"read-1","kind":null}`,
		`{"toolCallId":"read-1","locations":[{"path":"C:/scratch/export.md","line":9007199254740992}]}`,
		`{"toolCallId":"read-1","rawInput":{"path":"C:/scratch/neighbor.md"}}`,
	} {
		if got := s.enrichPermissionTool(owner, json.RawMessage(request)); string(got) != request {
			t.Errorf("conflicting request enriched: %s", got)
		}
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(s.enrichPermissionTool(owner, json.RawMessage(permissionTestRequest)), &got); err != nil {
		t.Fatal(err)
	}
	if string(got["rawInput"]) != `{"path":"C:/scratch/export.md","pattern":"invented","large":9007199254740993}` {
		t.Fatal("explicit raw input changed", string(got["rawInput"]))
	}
	if string(got["kind"]) != `"search"` {
		t.Fatal("valid context absent")
	}
}

func TestFoundationPermissionContextExpiresWithOwnership(t *testing.T) {
	for _, mode := range []string{"prompt", "attachment", "connection", "conversation", "closed", "parked"} {
		t.Run(mode, func(t *testing.T) {
			h, s, _, end := permissionContextFixture(t)
			defer end()
			owner := h.permissionOwner()
			s.observePermissionTool(owner, json.RawMessage(permissionTestTool))
			switch mode {
			case "prompt":
				end()
				end = s.BeginPromptStatus()
				defer end()
			case "attachment":
				s.ActivateNativeAttachment(NativeAttachment{NativeID: "new-native", Generation: 2})
			case "connection":
				h.BindConnection(&lifecycleConnection{})
			case "conversation":
				s = NewConversation(Identity{ID: s.ID()}, InitialActivity{Open: true}, false, false)
			case "closed":
				s.Close()
			case "parked":
				s.AbandonEndAt(time.Now)
				if !s.Parked() {
					t.Fatal("fixture did not enter parked state")
				}
			}
			if got := s.enrichPermissionTool(owner, json.RawMessage(permissionTestRequest)); string(got) != permissionTestRequest {
				t.Fatal("stale context enriched", string(got))
			}
		})
	}
}

func TestFoundationPermissionContextBoundsAndEviction(t *testing.T) {
	h, s, _, end := permissionContextFixture(t)
	defer end()
	owner := h.permissionOwner()
	for i := 0; i < permissionToolCount+1; i++ {
		s.observePermissionTool(owner, json.RawMessage(fmt.Sprintf(`{"sessionUpdate":"tool_call","toolCallId":"read-%d","kind":"read","title":"Bounded"}`, i)))
	}
	if len(s.statusPrompt.permissionTools.tools) != permissionToolCount {
		t.Fatal("observation count is not bounded")
	}
	request := json.RawMessage(`{"toolCallId":"read-0"}`)
	if got := s.enrichPermissionTool(owner, request); string(got) != string(request) {
		t.Fatal("evicted identity enriched")
	}
	s.observePermissionTool(owner, json.RawMessage(`{"sessionUpdate":"tool_call_update","toolCallId":"read-0","kind":"read"}`))
	if got := s.enrichPermissionTool(owner, request); string(got) != string(request) {
		t.Fatal("partial update resurrected evicted identity")
	}
	for _, field := range []string{"title", "name", "kind"} {
		tool := map[string]any{"sessionUpdate": "tool_call", "toolCallId": "large-" + field, "kind": "read", field: strings.Repeat("x", permissionFieldBytes+1)}
		update, _ := json.Marshal(tool)
		s.observePermissionTool(owner, update)
		request, _ := json.Marshal(map[string]string{"toolCallId": "large-" + field})
		if got := s.enrichPermissionTool(owner, request); string(got) != string(request) {
			t.Fatal("oversized field enriched", field)
		}
	}
	s.observePermissionTool(owner, json.RawMessage(`{"sessionUpdate":"tool_call","toolCallId":"path-read","kind":"read","rawInput":{"file_path":"C:/scratch/exact.md"}}`))
	var result map[string]json.RawMessage
	json.Unmarshal(s.enrichPermissionTool(owner, json.RawMessage(`{"toolCallId":"path-read","rawInput":{"file_path":"C:/scratch/exact.md"}}`)), &result)
	if string(result["locations"]) != `[{"path":"C:/scratch/exact.md"}]` {
		t.Fatal("bounded structured path missing", string(result["locations"]))
	}
}

func TestFoundationPermissionContextRefusesChangedAndOversizedPaths(t *testing.T) {
	for _, update := range []string{
		`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","kind":"execute"}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","name":"Bash"}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","rawInput":{"path":"C:/scratch/neighbor.md"}}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","rawInput":{"pattern":"now-default-directory"}}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","locations":[{"path":"` + strings.Repeat("p", permissionFieldBytes+1) + `"}]}`,
		`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","rawInput":{"path":"` + strings.Repeat("p", permissionFieldBytes+1) + `"}}`,
	} {
		h, s, _, end := permissionContextFixture(t)
		owner := h.permissionOwner()
		s.observePermissionTool(owner, json.RawMessage(permissionTestTool))
		s.observePermissionTool(owner, json.RawMessage(update))
		if got := s.enrichPermissionTool(owner, json.RawMessage(permissionTestRequest)); string(got) != permissionTestRequest {
			t.Fatal("changed/oversized context became authority")
		}
		end()
	}
}

func TestFoundationPermissionContextConcurrentCompletionAndRebinding(t *testing.T) {
	h, s, _, end := permissionContextFixture(t)
	defer end()
	owner := h.permissionOwner()
	s.observePermissionTool(owner, json.RawMessage(permissionTestTool))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			s.observePermissionTool(owner, json.RawMessage(`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","status":"pending"}`))
			s.enrichPermissionTool(owner, json.RawMessage(permissionTestRequest))
		}
	}()
	h.BindConnection(&lifecycleConnection{})
	end()
	<-done
	if got := s.enrichPermissionTool(owner, json.RawMessage(permissionTestRequest)); string(got) != permissionTestRequest {
		t.Fatal("completed/rebound request enriched")
	}
}

func TestFoundationPermissionContextReachesPendingThroughPartialUpdate(t *testing.T) {
	h, _, permissions, end := permissionContextFixture(t)
	defer end()
	h.NotifySessionUpdate("native", json.RawMessage(`{"sessionUpdate":"tool_call","toolCallId":"read-1","name":"Grep","kind":"search","title":"Search the invented export","locations":[{"path":"C:/scratch/export.md"}],"rawInput":{"path":"C:/scratch/export.md","pattern":"invented"}}`))
	h.NotifySessionUpdate("native", json.RawMessage(`{"sessionUpdate":"tool_call_update","toolCallId":"read-1","status":"pending"}`))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Request(ctx, "session/request_permission", json.RawMessage(`{"sessionId":"native","toolCall":{"toolCallId":"read-1","rawInput":{"path":"C:/scratch/export.md","pattern":"invented"}},"options":[{"optionId":"once","kind":"allow_once","name":"Allow once"}]}`))
	}()
	var pending []map[string]any
	deadline := time.After(3 * time.Second)
	for len(pending) == 0 {
		select {
		case <-deadline:
			t.Fatal("permission was not published")
		default:
		}
		pending = permissions.Pending()
		time.Sleep(time.Millisecond)
	}
	var tool map[string]any
	if err := json.Unmarshal(pending[0]["toolCall"].(json.RawMessage), &tool); err != nil {
		t.Fatal(err)
	}
	cancel()
	<-done
	if tool["kind"] != "search" || tool["name"] != "Grep" || tool["title"] != "Search the invented export" || tool["locations"] == nil {
		t.Fatalf("pending permission lost structured context: %v", tool)
	}
	input := tool["rawInput"].(map[string]any)
	if input["path"] != "C:/scratch/export.md" || input["pattern"] != "invented" {
		t.Fatal("request input changed")
	}
}
