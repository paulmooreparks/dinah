package codexagent

import (
	"encoding/json"
	"strings"
	"testing"

	"studio/internal/acp"
)

// A turn Codex starts while Dinah has no prompt outstanding is Codex's own. It is
// reported as a running task of type turn, as the Claude adapter reports its own
// turns, so the chat shows Working until turn/completed; before, it showed Idle.
// A turn Dinah prompted is not reported this way.
func TestATurnCodexStartsOnItsOwnIsReportedAsItsOwnTurn(t *testing.T) {
	h := &testHandler{}
	c := newConn(h)
	c.sessions["codex:fixture"] = &session{streamed: map[string]bool{}}
	notify := func(method string, p any) { c.notification(method, acp.Raw(p)) }
	updates := func() []string {
		h.mu.Lock()
		defer h.mu.Unlock()
		var out []string
		for _, e := range h.events {
			var n struct {
				Update struct {
					SessionUpdate string `json:"sessionUpdate"`
					TaskType      string `json:"taskType"`
					State         string `json:"state"`
					ID            string `json:"asyncTaskId"`
				} `json:"update"`
			}
			_ = json.Unmarshal(e, &n)
			if strings.HasPrefix(n.Update.SessionUpdate, "async_task") {
				out = append(out, n.Update.SessionUpdate+"/"+n.Update.TaskType+"/"+n.Update.State+"/"+n.Update.ID)
			}
		}
		return out
	}
	notify("turn/started", map[string]any{"threadId": "fixture", "turn": turn{ID: "own"}})
	if got := updates(); len(got) != 1 || !strings.HasPrefix(got[0], "async_task_spawned/turn/running/") {
		t.Fatalf("Codex's own turn was not reported as its own turn: %v", got)
	}
	notify("turn/completed", map[string]any{"threadId": "fixture", "turn": turn{ID: "own"}})
	if got := updates(); len(got) != 2 || !strings.HasPrefix(got[1], "async_task_state_update//completed/") || strings.TrimPrefix(got[0], "async_task_spawned/turn/running/") != strings.TrimPrefix(got[1], "async_task_state_update//completed/") {
		t.Fatalf("the end of Codex's own turn was not reported: %v", got)
	}

	// A turn Dinah prompted is waited for by its prompt, and reports nothing of this kind.
	c.mu.Lock()
	c.sessions["codex:fixture"].completion = make(chan turn, 1)
	c.mu.Unlock()
	notify("turn/started", map[string]any{"threadId": "fixture", "turn": turn{ID: "prompted"}})
	notify("turn/completed", map[string]any{"threadId": "fixture", "turn": turn{ID: "prompted"}})
	if got := updates(); len(got) != 2 {
		t.Fatalf("a prompted turn was reported as Codex's own: %v", got)
	}
}
