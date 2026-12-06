package main

import (
	"errors"
	"testing"

	"studio/internal/sessionhost"
)

// A page that starts or resyncs asks for every chat's state. That call records
// the new states on the chats, and the timed pass then finds nothing changed, so a
// chat's own information, which its row reads first, was never sent with the new
// state and the row stayed as it was until the chat changed again. The call now
// sends the information of each chat whose state it recorded, as the pass does.
func TestTheCallForEveryStateSendsTheChatsItChanged(t *testing.T) {
	a, _, chats := askTestApp(t)
	var sent testCollector[sessionhost.Info]
	a.sink = func(name string, data any) {
		if name == sessionhost.EventSession {
			if info, ok := data.(sessionhost.Info); ok && info.ID == chats["A"].ID() {
				sent.Add(info)
			}
		}
	}
	a.sendChatStates()
	noteTurnResult("chat-A", errors.New("broke"))
	defer noteTurnResult("chat-A", nil)
	before := len(sent.Snapshot())
	a.ChatStates()
	a.sendChatStates()
	for _, info := range sent.Snapshot()[before:] {
		if info.State != nil && info.State.Exec != nil && info.State.Exec.State == execStuck {
			return
		}
	}
	t.Fatalf("the chat's own information was not sent with its new state: %+v", sent.Snapshot()[before:])
}
