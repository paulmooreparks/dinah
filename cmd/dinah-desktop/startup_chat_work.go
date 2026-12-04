package main

// StartupChatWork identifies restored windows whose persisted work requires a
// connection even while their views remain deferred. QueueStore owns queue
// discovery; the restart owner owns the record of interrupted turns.
func (a *App) StartupChatWork(openChats []string) []string {
	if a.foundation != nil {
		return nil
	}
	work := make(map[string]bool)
	if a.queueStore != nil {
		for _, id := range a.queueStore.Chats() {
			work[id] = true
		}
	}
	pausedMu.Lock()
	paused := readPaused()
	pausedMu.Unlock()
	for _, chat := range paused.Chats {
		work[chat.Chat] = true
	}
	result := []string{}
	for _, id := range openChats {
		if id != "" && work[id] {
			result = append(result, id)
			delete(work, id)
		}
	}
	return result
}
