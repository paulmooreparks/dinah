package main

import (
	"testing"
	"time"
)

// Codex's app-server took 8 to 10 seconds to answer its first initialize on an
// idle machine (7 December 2026), and with several chats waking at once one start
// passed the 20 seconds Codex was allowed, so a woken chat failed to open with
// "initialize Codex: context deadline exceeded". Codex now has the minute the
// other providers that start a program have.
func TestCodexHasTheSameInitializeBoundAsTheOtherProviders(t *testing.T) {
	for _, adapter := range []*providerAdapter{claudeAdapter, devinAdapter, antigravityAdapter} {
		if codexAdapter.initWithin < adapter.initWithin {
			t.Fatalf("Codex may take %v to initialize, %s %v", codexAdapter.initWithin, adapter.id, adapter.initWithin)
		}
	}
	if codexAdapter.initWithin < time.Minute {
		t.Fatalf("Codex may take only %v to initialize", codexAdapter.initWithin)
	}
}
