package sessionhost

import "strconv"

// FoundationWork is a copied observation of the host's current prompt turn.
// Background work alone cannot make a historical tool group active.
type FoundationWork struct {
	ProviderSessionID string `json:"providerSessionId"`
	HostTurn          string `json:"hostTurn"`
	Active            bool   `json:"active"`
}

func (c *Conversation) FoundationWork() FoundationWork {
	c.mu.Lock()
	defer c.mu.Unlock()
	return FoundationWork{ProviderSessionID: c.ProviderSessionID(), HostTurn: strconv.FormatUint(c.turns.generation, 10), Active: c.turns.promptActive && c.activity.OpenLocked()}
}
