package main

import (
	"context"
	"testing"

	"studio/internal/foundation"
)

// A chat that is not open in this run is listed as closed. Without a state its
// row in Chats said Unknown, although the engine knows it is closed.
func TestChatDirectoryListsAChatNotOpenAsClosed(t *testing.T) {
	a, store, root := openFoundationDeleteTestApp(t)
	ctx := context.Background()
	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}

	// The window starts again on the same profile, and the chat is not opened.
	a2, _ := providerTestApp(t)
	store2, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	a2.foundation = store2

	page, err := a2.ReadChatDirectory(foundation.DirectoryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range page.Chats {
		if c.ID != info.ID {
			continue
		}
		if c.State == nil || c.State.Life != lifeClosed || c.State.Exec != nil {
			t.Fatalf("a chat not open in this run is listed with state %+v, want closed", c.State)
		}
		return
	}
	t.Fatalf("the chat %s is not in the directory", info.ID)
}
