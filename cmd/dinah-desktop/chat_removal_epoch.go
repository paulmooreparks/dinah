package main

// publishRemovedChats runs while the cleanup lock still excludes restore,
// after all old owners and their openings have been disposed. A fresh
// allocator boundary is shared by every identity in the logical removal.
func (a *App) publishRemovedChats(ids []string) {
	a.mu.Lock()
	cutoff := a.runtime.RetireOwnersLocked(ids)
	a.mu.Unlock()
	for _, id := range ids {
		a.emit("chat:removed", map[string]string{"sessionId": id, "retiredThroughEpoch": cutoff})
	}
}

func (a *App) retiredThroughEpoch(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runtime.RetiredThroughEpochLocked(id)
}

func (a *App) publishRestoredChat(id string) {
	a.emit("chat:restored", map[string]string{"sessionId": id, "retiredThroughEpoch": a.retiredThroughEpoch(id)})
}
