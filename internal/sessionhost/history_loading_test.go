package sessionhost

import "testing"

func TestInfoDistinguishesBackgroundOpenFromReadyHistory(t *testing.T) {
	c := NewConversation(Identity{ID: "background", Provider: "codex", Cwd: t.TempDir()}, InitialActivity{Open: true}, true, true)
	if !c.Info().HistoryLoading {
		t.Fatal("an admitted open must report its unfinished history")
	}
	c.EndReplay()
	if !c.Info().HistoryLoading {
		t.Fatal("provider settings are still restoring")
	}
	c.SetRestoring(false)
	if c.Info().HistoryLoading {
		t.Fatal("completed restore must release the window's checkpoint read")
	}
}

// A chat whose opening failed is closed, and a closed chat is not loading its
// history. The page reopened a chat each time it was told otherwise, which
// made a single failed open repeat itself many times a second.
func TestInfoOfAClosedChatIsNotLoadingHistory(t *testing.T) {
	c := NewConversation(Identity{ID: "failed", Provider: "codex", Cwd: t.TempDir()}, InitialActivity{Open: true}, true, true)
	if !c.Info().HistoryLoading {
		t.Fatal("an admitted open must report its unfinished history")
	}
	c.Close()
	if info := c.Info(); info.Open || info.HistoryLoading {
		t.Fatalf("a chat closed during its opening reports open=%v historyLoading=%v, want both false", info.Open, info.HistoryLoading)
	}
}
