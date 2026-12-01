package main

import (
	"time"

	"studio/internal/sessionhost"
)

// historyResidencyReport is an internal diagnostics seam, not a page method.
// The registry lock protects only a bounded set of conversation references.
func (a *App) historyResidencyReport(maxChats int) sessionhost.HistoryResidencySnapshot {
	began := time.Now()
	if maxChats <= 0 {
		maxChats = 64
	}
	maxChats = min(maxChats, sessionhost.HistoryResidencyMaxChats)
	if !a.mu.TryLock() {
		return sessionhost.HistoryResidencySnapshot{State: "busy", Chats: []sessionhost.HistoryResidencyRecord{}, TotalChats: -1, BudgetNS: int64(sessionhost.HistoryResidencyInspectionBudget), ElapsedNS: time.Since(began).Nanoseconds()}
	}
	chats, total := a.runtime.ConversationRefsLocked(maxChats)
	a.mu.Unlock()
	return sessionhost.InspectHistoryResidency(chats, total, began, began.Add(sessionhost.HistoryResidencyInspectionBudget))
}
