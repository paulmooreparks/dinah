package sessionhost

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/acp"
)

func TestPermissionCancellationRepliesBeforeAttachmentWriterAndJoins(t *testing.T) {
	h, s, _, end := permissionContextFixture(t)
	end()
	h.host.RedactContexts = func(text string) string { return text }
	client, peer := net.Pipe()
	transport := acp.Connect(client, client, h, acp.Options{})
	t.Cleanup(func() { transport.Close(); peer.Close() })
	h.BindConnection(transport)
	s.ActivateNativeAttachment(NativeAttachment{NativeID: "native", ProviderSessionID: "provider-attachment", Generation: 2, Connection: transport})
	end = s.BeginPromptStatus()
	defer end()
	h.host.AcquireSession = func(conn Connection, native string) (string, func(), bool) {
		if conn != transport || native != "native" {
			return "", nil, false
		}
		return s.ID(), s.ReadNativeAttachment(), true
	}
	var keys atomic.Int64
	registered := make(chan struct{}, 2)
	permissions := NewPermissions(PermissionHost{NextKey: func() string { return fmt.Sprint(keys.Add(1)) }, Emit: func(name string, _ any) {
		if name == "agent:permission" {
			registered <- struct{}{}
		}
	}, NoticeQuestion: func(string, string, json.RawMessage) {}})
	h.host.AskPermission = func(ctx context.Context, id string, raw json.RawMessage, options []acp.PermissionOption) (string, bool) {
		return permissions.Ask(ctx, id, nil, raw, options)
	}
	runner, _ := turnFixture()
	runner.host.LookupConversation = func(string) *Conversation { return s }
	runner.host.SessionConnection = func(c *Conversation) Connection { return c.NativeConnection() }
	runner.host.CancelQuestions = permissions.CancelSession
	var wireMu sync.Mutex
	counts := map[int]int{}
	var wireFailure string
	peerDone := make(chan struct{})
	go func() {
		defer close(peerDone)
		dec, enc := json.NewDecoder(peer), json.NewEncoder(peer)
		var promptID json.RawMessage
		for {
			var m struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Result struct {
					Outcome struct {
						Outcome string `json:"outcome"`
					} `json:"outcome"`
				} `json:"result"`
			}
			if dec.Decode(&m) != nil {
				return
			}
			if m.Method == "session/prompt" {
				promptID = m.ID
				for _, id := range []int{101, 102} {
					if enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": "session/request_permission", "params": map[string]any{"sessionId": "native", "toolCall": map[string]string{"toolCallId": fmt.Sprint(id)}, "options": []map[string]string{{"optionId": "once", "kind": "allow_once", "name": "Allow once"}}}}) != nil {
						return
					}
				}
			} else if len(m.ID) > 0 {
				var id int
				json.Unmarshal(m.ID, &id)
				wireMu.Lock()
				counts[id]++
				if m.Result.Outcome.Outcome != "cancelled" {
					wireFailure = "permission response was not cancelled"
				}
				complete := counts[101] > 0 && counts[102] > 0
				wireMu.Unlock()
				if complete {
					if enc.Encode(map[string]any{"jsonrpc": "2.0", "id": promptID, "result": map[string]string{"stopReason": "cancelled"}}) != nil {
						return
					}
				}
			}
		}
	}()
	workDone := make(chan error, 1)
	if !runner.StartWork(func() {
		var response acp.PromptResult
		err := transport.Call(t.Context(), "session/prompt", acp.PromptParams{SessionID: "native"}, &response)
		if err == nil && response.StopReason != "cancelled" {
			err = fmt.Errorf("unexpected terminal %s", response.StopReason)
		}
		workDone <- err
	}) {
		t.Fatal("runner refused work")
	}
	for i := 0; i < 2; i++ {
		select {
		case <-registered:
		case <-time.After(3 * time.Second):
			t.Fatal("reverse permission did not register")
		}
	}
	permissions.CancelSession("unrelated-chat")
	if len(permissions.Pending()) != 2 {
		t.Fatal("wrong session cancellation crossed attribution")
	}
	releaseWriter := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(releaseWriter) })
	writerDone := make(chan struct{})
	go func() { release := s.WriteNativeAttachment(); <-releaseWriter; release(); close(writerDone) }()
	deadline := time.Now().Add(3 * time.Second)
	for s.binding.TryRLock() {
		s.binding.RUnlock()
		if time.Now().After(deadline) {
			t.Fatal("writer did not reach attachment boundary")
		}
		runtime.Gosched()
	}
	cancelDone := make(chan error, 1)
	go func() { cancelDone <- runner.CancelConversation(s) }()
	// The writer releases immediately once the two reverse requests let it in.
	releaseOnce.Do(func() { close(releaseWriter) })
	select {
	case err := <-cancelDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("CancelConversation waited behind the attachment writer before settling pending permissions")
		// Fixture cleanup releases the reproduced cycle; this is never a product retry.
		permissions.CancelSession(s.ID())
		select {
		case <-cancelDone:
		case <-time.After(3 * time.Second):
			t.Fatal("fixture could not release reproduced cancellation cycle")
		}
	}
	select {
	case err := <-workDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("native prompt did not return after cancelled replies")
	}
	if !runner.Close(time.Second) {
		t.Fatal("shutdown failed to join owned prompt")
	}
	<-writerDone
	if len(permissions.Pending()) != 0 {
		t.Fatal("pending permissions survived cancellation")
	}
	transport.Close()
	peer.Close()
	<-peerDone
	wireMu.Lock()
	defer wireMu.Unlock()
	if wireFailure != "" || counts[101] != 1 || counts[102] != 1 {
		t.Fatal("reverse reply outcomes/counts", wireFailure, counts)
	}
}
