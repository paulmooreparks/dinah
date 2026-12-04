package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func TestFoundationNativeBindingConcurrentAddressValidation(t *testing.T) {
	app, conn := providerTestApp(t)
	// This test exercises runtime address validation without opening any database.
	app.foundation = &foundation.Store{}
	s := sessionhost.NewConversation(sessionhost.Identity{ID: "stable-chat", Provider: "codex", NativeID: "native-0", ProviderSessionID: "attachment-0"}, sessionhost.InitialActivity{Open: true}, false, false)
	app.mu.Lock()
	app.runtime.PutConversationLocked(s.ID(), s)
	app.mu.Unlock()
	var current atomic.Int64
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 300; j++ {
				native := fmt.Sprintf("native-%d", current.Load())
				id, release, ok := app.foundationAcquireIncoming(conn, native)
				if !ok {
					continue
				}
				if id != s.ID() || s.NativeID() != native {
					t.Error("accepted an address belonging to a different active attachment")
				}
				release()
			}
		}()
	}
	for i := int64(1); i <= 300; i++ {
		release := s.WriteNativeAttachment()
		s.ActivateNativeAttachment(sessionhost.NativeAttachment{Provider: "codex", NativeID: fmt.Sprintf("native-%d", i), ProviderSessionID: fmt.Sprintf("attachment-%d", i), Generation: i + 1})
		current.Store(i)
		release()
	}
	group.Wait()
	if _, release, ok := app.foundationAcquireIncoming(conn, "native-0"); ok {
		release()
		t.Fatal("old native session remains attached")
	}
	if id, release, ok := app.foundationAcquireIncoming(conn, "native-300"); !ok || id != s.ID() {
		t.Fatal("current attachment is unavailable")
	} else {
		release()
	}
	if _, release, ok := app.foundationAcquireIncoming(newTestProviderConnection(), "native-300"); ok {
		release()
		t.Fatal("cross-connection native event accepted")
	}
}
