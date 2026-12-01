package main

import (
	"runtime/debug"
	"time"
)

// releaseIdleChatHistories uses the existing host-owned cleanup timer. It does
// not close providers, page windows or event logs. Registry callbacks and
// pending-work queries run before acquiring a conversation's history owner.
func (a *App) releaseIdleChatHistories(now time.Time) {
	a.mu.Lock()
	chats := a.runtime.ConversationsLocked()
	a.mu.Unlock()
	released := 0
	for _, chat := range chats {
		if !chat.IdleHistoryDue(now) {
			continue
		}
		if a.permissions().HasPending(chat.ID()) {
			continue
		}
		invocations, err := conversationAppletInvocations(chat.Cwd(), chat.ID())
		if err != nil {
			continue
		}
		pending := false
		for _, invocation := range invocations {
			if invocation.Status == "running" || invocation.Status == "waiting" {
				pending = true
				break
			}
		}
		if !pending {
			if chat.ReleaseIdleHistory(now) {
				released++
			}
		}
	}
	// This sweep runs on the cleanup worker, outside the registry, history and
	// conversation locks. Request an OS return once after a successful batch.
	if released > 0 {
		began := time.Now()
		debug.FreeOSMemory()
		logf("chat", "info", "idle history sweep released %d chats; memory return took %s", released, time.Since(began))
	}
}
