package sessionhost

import (
	"encoding/json"
	"testing"
)

// Background work belongs to the provider attachment that reported it. After a
// switch to another provider the old attachment's updates are refused, so a task
// it reported could never end: a chat switched from Codex on 4 December 2026
// still showed that task two days later, and Restart to Update waited for it.
func TestASwitchToAnotherProviderDropsTheOldProvidersTasks(t *testing.T) {
	c := NewConversation(Identity{ID: "switched", Provider: "codex", Cwd: t.TempDir()}, InitialActivity{Open: true}, false, false)
	c.ActivateNativeAttachment(NativeAttachment{Provider: "codex", NativeID: "codex-thread", Generation: 1})
	spawn := json.RawMessage(`{"sessionUpdate":"async_task_spawned","asyncTaskId":"watch","taskType":"shell","name":"gh run watch"}`)
	if !c.BackgroundUpdate(spawn) || c.State().WorkActivity().Tasks != 1 {
		t.Fatal("the first provider's task was not recorded")
	}
	// Reattaching the same native session keeps what that session reported.
	c.ActivateNativeAttachment(NativeAttachment{Provider: "codex", NativeID: "codex-thread", Generation: 2})
	if got := c.State().WorkActivity().Tasks; got != 1 {
		t.Fatalf("reattaching the same session dropped its task: %d", got)
	}
	c.ActivateNativeAttachment(NativeAttachment{Provider: "antigravity", NativeID: "antigravity-session", Generation: 3})
	if got := c.State().WorkActivity(); got.Tasks != 0 || got.Busy() {
		t.Fatalf("after a switch the old provider's task remains: %+v", got)
	}
}

// A chat made in this run has no attachment until it is reopened or switched;
// its identity says which session reported its tasks.
func TestTheFirstSwitchOfANewChatDropsItsProvidersTasks(t *testing.T) {
	c := NewConversation(Identity{ID: "new", Provider: "codex", NativeID: "codex-thread", Cwd: t.TempDir()}, InitialActivity{Open: true}, false, false)
	c.BackgroundUpdate(json.RawMessage(`{"sessionUpdate":"async_task_spawned","asyncTaskId":"build","taskType":"shell","name":"Build"}`))
	c.ActivateNativeAttachment(NativeAttachment{Provider: "codex", NativeID: "codex-thread", Generation: 1})
	if got := c.State().WorkActivity().Tasks; got != 1 {
		t.Fatalf("attaching the session the chat already runs dropped its task: %d", got)
	}
	d := NewConversation(Identity{ID: "new2", Provider: "codex", NativeID: "codex-thread-2", Cwd: t.TempDir()}, InitialActivity{Open: true}, false, false)
	d.BackgroundUpdate(json.RawMessage(`{"sessionUpdate":"async_task_spawned","asyncTaskId":"build","taskType":"shell","name":"Build"}`))
	d.ActivateNativeAttachment(NativeAttachment{Provider: "antigravity", NativeID: "antigravity-session", Generation: 1})
	if got := d.State().WorkActivity().Tasks; got != 0 {
		t.Fatalf("the first switch of a new chat kept its old provider's task: %d", got)
	}
}
