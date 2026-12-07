package main

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"studio/internal/acp"
)

// A chat that a person's opening has under way when Delete is pressed: the opening
// has read the chat but has not yet put a session in the runtime. Whatever Delete
// does, the chat must end either removed with no session left behind, or kept with
// its session, never both.
func TestFoundationRemoveWhileAPersonsOpeningIsUnderWay(t *testing.T) {
	for name, native := range map[string]string{"opening on a new session": "", "opening on the stored session": "stored-native"} {
		t.Run(name, func(t *testing.T) {
			f := newReopenFixture(t, "codex", native, `{"model":"initial"}`, []acp.ConfigOption{modelOffer()})
			entered, release := make(chan struct{}, 1), make(chan struct{})
			hold := func() {
				select {
				case entered <- struct{}{}:
				default:
				}
				<-release
			}
			if native == "" {
				f.peer.onNew = hold
			} else {
				f.peer.onResume = hold
			}
			opened := make(chan error, 1)
			go func() {
				_, err := f.a.OpenSessionAt(f.ws, f.chat.ID)
				opened <- err
			}()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				close(release)
				t.Fatal("the opening did not reach the provider")
			}
			removed := make(chan error, 1)
			go func() { removed <- f.a.RemoveChat(f.chat.ID) }()
			var removeErr error
			var finished bool
			select {
			case removeErr = <-removed:
				finished = true
			case <-time.After(300 * time.Millisecond):
			}
			close(release)
			openErr := <-opened
			if !finished {
				removeErr = <-removed
			}
			t.Logf("remove while opening: removed=%v (finished before release: %v), open=%v", removeErr, finished, openErr)
			_, chatErr := f.store.Chat(t.Context(), f.chat.ID)
			live := f.a.session(f.chat.ID)
			hidden := errors.Is(chatErr, sql.ErrNoRows)
			if hidden && live != nil && live.Open() {
				t.Fatal("the chat is in the Recycle Bin and its session was left open")
			}
			if !hidden && removeErr == nil {
				t.Fatalf("removal reported success but the chat is still listed: %v", chatErr)
			}
		})
	}
}
