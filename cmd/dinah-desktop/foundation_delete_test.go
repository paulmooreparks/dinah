package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"studio/internal/foundation"
)

// Delete Chat moves a chat to the Recycle Bin. These tests cover the erasure beneath
// it, foundationRemoveChat, which the Recycle Bin's final deletion uses.
func openFoundationDeleteTestApp(t *testing.T) (*App, *foundation.Store, string) {
	t.Helper()
	a, _ := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store
	return a, store, root
}

func TestFoundationDeleteStopsDetachesAndPreservesSharedPicture(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	ctx := context.Background()

	info1, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	info2, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s1 := a.session(info1.ID)
	s2 := a.session(info2.ID)
	if s1 == nil || s2 == nil {
		t.Fatal("expected both live sessions")
	}

	sharedBytes := []byte("invented-shared-picture-bytes")
	uniqueBytes := []byte("invented-unique-picture-bytes")

	k1, _, err := store.StartMessage(ctx, foundation.MessageInput{ChatID: s1.ID(), SessionID: s1.ProviderSessionID(), EventID: foundation.NewID(), Role: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AppendToMessage(ctx, k1, "text", strings.NewReader("first chat message")); err != nil {
		t.Fatal(err)
	}
	sharedPic, err := store.AddPicture(ctx, k1, "image/png", bytes.NewReader(sharedBytes))
	if err != nil {
		t.Fatal(err)
	}
	uniquePic, err := store.AddPicture(ctx, k1, "image/png", bytes.NewReader(uniqueBytes))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CompleteMessage(ctx, k1); err != nil {
		t.Fatal(err)
	}

	k2, _, err := store.StartMessage(ctx, foundation.MessageInput{ChatID: s2.ID(), SessionID: s2.ProviderSessionID(), EventID: foundation.NewID(), Role: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.AddPicture(ctx, k2, "image/png", bytes.NewReader(sharedBytes)); err != nil {
		t.Fatal(err)
	}
	if err = store.CompleteMessage(ctx, k2); err != nil {
		t.Fatal(err)
	}

	// RemoveChat must detach live runtime, delete rows + unique picture, and keep shared picture.
	if err = a.foundationRemoveChat(s1.ID()); err != nil {
		t.Fatalf("RemoveChat failed: %v", err)
	}
	if a.session(s1.ID()) != nil {
		t.Fatal("deleted chat remained in live runtime")
	}
	if _, err = store.Chat(ctx, s1.ID()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected deleted chat to be gone, got err=%v", err)
	}
	if _, err = store.OpenPicture(ctx, k1, uniquePic.Hash); err == nil {
		t.Fatal("unreferenced unique picture survived deletion")
	}

	// Second chat and shared picture must survive intact.
	f, err := store.OpenPicture(ctx, k2, sharedPic.Hash)
	if err != nil {
		t.Fatalf("shared picture lost after deleting first chat: %v", err)
	}
	got, err := io.ReadAll(f)
	f.Close()
	if err != nil || !bytes.Equal(got, sharedBytes) {
		t.Fatalf("shared picture bytes mismatch: err=%v", err)
	}

	// Repeated RemoveChat is idempotent.
	if err = a.foundationRemoveChat(s1.ID()); err != nil {
		t.Fatalf("repeated RemoveChat failed: %v", err)
	}
}

func TestFoundationDeleteGateBlocksSendAndSwitchAdmission(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	ctx := context.Background()

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}
	if err = a.foundationDeletionAllowed(s.ID()); err != nil {
		t.Fatalf("active chat should be allowed: %v", err)
	}

	// Switching blocks new ordinary registration, but it is not a durable
	// deletion marker for an already-owned runner or controlled first handoff.
	s.SetSwitching(true)
	admitted, err := a.registerFoundationProviderRun(s, func() bool { return s.AdmitProviderRun(nil) })
	if err != nil || admitted {
		t.Fatalf("ordinary runner entered lifecycle exclusion: admitted=%v err=%v", admitted, err)
	}
	if err = a.beginNativePrompt(ctx, s); err != nil {
		t.Fatalf("current already-owned prompt was falsely labelled deleted: %v", err)
	}
	s.SetSwitching(false)

	// After release on an active chat, admission works again.
	if err = a.foundationDeletionAllowed(s.ID()); err != nil {
		t.Fatalf("expected admission allowed after switching cleared: %v", err)
	}
}

func TestFoundationDeleteInterruptedRetryAfterRestart(t *testing.T) {
	a, store, root := openFoundationDeleteTestApp(t)
	ctx := context.Background()

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	chat, err := store.Chat(ctx, s.ID())
	if err != nil {
		t.Fatal(err)
	}

	// Place a regular file at history-exports so DeleteChat commits chats.deleting=1
	// and removes DB child rows, then fails at export cleanup leaving a durable tombstone.
	obstruct := filepath.Join(root, "history-exports")
	if err = os.WriteFile(obstruct, []byte("obstruct export dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = a.foundationRemoveChat(s.ID()); err == nil {
		t.Fatal("expected obstructed deletion to fail")
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate restart with a fresh App and Store on the same foundation root.
	a2, _ := providerTestApp(t)
	store2, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	a2.foundation = store2

	// Ordinary paths and admission must exclude the deleting chat after restart.
	if _, err = a2.FoundationChat(s.ID()); !errors.Is(err, foundation.ErrChatDeleting) {
		t.Fatalf("FoundationChat should return ErrChatDeleting, got %v", err)
	}
	if err = a2.foundationDeletionAllowed(s.ID()); !errors.Is(err, foundation.ErrChatDeleting) {
		t.Fatalf("foundationDeletionAllowed should return ErrChatDeleting after restart, got %v", err)
	}
	dirPage, err := a2.ReadChatDirectory(foundation.DirectoryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range dirPage.Chats {
		if c.ID == s.ID() {
			t.Fatal("deleting chat appeared in ordinary directory after restart")
		}
	}

	// ListDeletingChats exposes the stable retry identity.
	pending, err := a2.ListDeletingChats("", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ChatID != s.ID() || pending[0].Generation != chat.Generation {
		t.Fatalf("unexpected ListDeletingChats result: %+v", pending)
	}

	// Wrong generation must fail and preserve tombstone.
	if err = a2.RetryDeletingChat(s.ID(), strconv.FormatInt(chat.Generation+1, 10)); !errors.Is(err, foundation.ErrSwitchChanged) {
		t.Fatalf("expected ErrSwitchChanged on stale generation, got %v", err)
	}

	// Remove obstruction and retry explicitly with the recorded generation.
	if err = os.Remove(obstruct); err != nil {
		t.Fatal(err)
	}
	if err = a2.RetryDeletingChat(s.ID(), strconv.FormatInt(pending[0].Generation, 10)); err != nil {
		t.Fatalf("RetryDeletingChat failed: %v", err)
	}

	remaining, err := a2.ListDeletingChats("", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected empty ListDeletingChats after retry completion, got %+v", remaining)
	}
	if _, err = store2.Chat(ctx, s.ID()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected chat row erased after retry, got %v", err)
	}
}

func TestFoundationDeleteSessionAndHideSessionDelegate(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	ctx := context.Background()

	info1, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	info2, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = a.DeleteSession(info1.ID); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	if err = a.HideSession(info2.ID); err != nil {
		t.Fatalf("HideSession failed: %v", err)
	}
	if _, err = store.Chat(ctx, info1.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("DeleteSession did not delete chat: %v", err)
	}
	if _, err = store.Chat(ctx, info2.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("HideSession did not delete chat: %v", err)
	}
}

func TestFoundationRetryDeletingChatStaleGenerationPreservesLiveRuntime(t *testing.T) {
	a, store, _ := openFoundationDeleteTestApp(t)
	ctx := context.Background()

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}
	chat, err := store.Chat(ctx, s.ID())
	if err != nil {
		t.Fatal(err)
	}

	// Mismatched generation returns ErrSwitchChanged and matching generation on an
	// active (non-deleting) chat returns ErrInvalid; both refuse before detaching
	// or closing the live runtime.
	cases := []struct {
		gen  int64
		want error
	}{
		{chat.Generation + 1, foundation.ErrSwitchChanged},
		{chat.Generation, foundation.ErrInvalid},
	}
	for _, tc := range cases {
		if err = a.RetryDeletingChat(s.ID(), strconv.FormatInt(tc.gen, 10)); !errors.Is(err, tc.want) {
			t.Fatalf("RetryDeletingChat(gen=%d) = %v, want %v", tc.gen, err, tc.want)
		}
		if a.session(s.ID()) != s || !s.State().Open {
			t.Fatalf("stale RetryDeletingChat(gen=%d) detached or closed active live session", tc.gen)
		}
		afterChat, err := store.Chat(ctx, s.ID())
		if err != nil || afterChat.Generation != chat.Generation {
			t.Fatalf("stale RetryDeletingChat(gen=%d) altered chat row: %+v, %v", tc.gen, afterChat, err)
		}
	}
}

func TestFoundationDeleteWaitsForAdmittedHandlerBarrier(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}

	// Simulate an already-admitted incoming handler holding the native attachment read lease.
	admittedID, releaseHandler, ok := a.foundationAcquireIncoming(conn, s.NativeID())
	if !ok || admittedID != s.ID() {
		t.Fatalf("expected admitted incoming handler for %s, got ok=%v id=%q", s.ID(), ok, admittedID)
	}

	done := make(chan error, 1)
	go func() {
		done <- a.foundationRemoveChat(s.ID())
	}()

	// Wait until deletion marks live switching; deletion must remain blocked behind the handler lease.
	deadline := time.Now().Add(2 * time.Second)
	for !s.FoundationSwitching() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.FoundationSwitching() {
		releaseHandler()
		t.Fatal("deletion did not mark switching state")
	}
	select {
	case err := <-done:
		releaseHandler()
		t.Fatalf("deletion finished while admitted handler still held attachment lease: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	// Chat row must not be erased yet while handler is active.
	if _, err := store.Chat(ctx, s.ID()); errors.Is(err, sql.ErrNoRows) {
		releaseHandler()
		t.Fatal("chat row erased before admitted handler finished")
	}

	// Release the handler lease; deletion must now complete cleanly.
	releaseHandler()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RemoveChat failed after handler release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RemoveChat did not finish after handler release")
	}

	// Any subsequent incoming handler must be refused and no post-deletion row exists.
	if _, rel, accepted := a.foundationAcquireIncoming(conn, s.NativeID()); accepted {
		rel()
		t.Fatal("post-deletion incoming handler was accepted")
	}
	if _, err := store.Chat(ctx, s.ID()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected chat erased, got %v", err)
	}
}

type blockingPromptConn struct {
	*testProviderConnection
	entered chan struct{}
	release chan struct{}
}

func (b *blockingPromptConn) Call(ctx context.Context, method string, params, out any) error {
	if method == "session/prompt" {
		select {
		case b.entered <- struct{}{}:
		default:
		}
		<-b.release
	}
	return b.testProviderConnection.Call(ctx, method, params, out)
}

func TestFoundationDeleteWaitsForActiveProviderRunnerBarrier(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store

	blocker := &blockingPromptConn{
		testProviderConnection: conn,
		entered:                make(chan struct{}, 1),
		release:                make(chan struct{}),
	}
	initial := a.runtime.ProviderLocked("codex").Initialization()
	a.runtime.PutProviderLocked("codex", newTestProvider(blocker, initial))

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}

	if err = a.Send(s.ID(), "invented prompt held by barrier", nil, nil); err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	select {
	case <-blocker.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("provider prompt did not start")
	}

	done := make(chan error, 1)
	go func() {
		done <- a.foundationRemoveChat(s.ID())
	}()

	// Wait until deletion marks switching; deletion must block on WaitProviderRuns until runner exits.
	deadline := time.Now().Add(2 * time.Second)
	for !s.FoundationSwitching() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.FoundationSwitching() {
		close(blocker.release)
		t.Fatal("deletion did not mark switching state")
	}
	select {
	case err := <-done:
		close(blocker.release)
		t.Fatalf("deletion finished while provider runner was still active: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	if _, err := store.Chat(ctx, s.ID()); errors.Is(err, sql.ErrNoRows) {
		close(blocker.release)
		t.Fatal("chat row erased before provider runner drained")
	}

	// Release provider runner; WaitProviderRuns completes through final CommitTurn and deletion succeeds.
	close(blocker.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RemoveChat failed after runner release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RemoveChat did not finish after runner release")
	}
	if _, err := store.Chat(ctx, s.ID()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected chat erased after runner drain, got %v", err)
	}
}

func TestFoundationNormalDeleteExcludesConcurrentSwitchAndPendingAdmission(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}

	// Hold an admitted incoming handler lease so deletion blocks inside DeleteChatWithLifecycle's drain callback.
	_, releaseHandler, ok := a.foundationAcquireIncoming(conn, s.NativeID())
	if !ok {
		t.Fatal("expected incoming handler admission")
	}

	deleteDone := make(chan error, 1)
	go func() {
		deleteDone <- a.foundationRemoveChat(s.ID())
	}()

	deadline := time.Now().Add(2 * time.Second)
	for !s.FoundationSwitching() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.FoundationSwitching() {
		releaseHandler()
		t.Fatal("deletion did not enter drain under shared serializer")
	}

	// Competing Store.Switch and pending runner admission must both block behind deletion's serializer.
	switchDone := make(chan error, 1)
	go func() {
		_, swErr := store.Switch(ctx, foundation.SwitchRequest{
			ChatID:   s.ID(),
			Provider: "codex",
			Model:    "gpt-test",
		}, foundation.SwitchHost{
			EndTurn:     func(context.Context, foundation.Chat, bool) (func(), error) { return func() {}, nil },
			WriteExport: func(context.Context, foundation.Chat, int64, io.Writer) error { return nil },
			Allocate: func(context.Context, foundation.SwitchTarget) (foundation.ProviderSession, error) {
				return foundation.ProviderSession{ID: "ps-new", ChatID: s.ID(), Provider: "codex", NativeID: "native-new"}, nil
			},
			Activated: func(foundation.SwitchAttachment) {},
			Send: func(context.Context, foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
				return foundation.SwitchSendAccepted, nil
			},
		})
		switchDone <- swErr
	}()

	admitDone := make(chan error, 1)
	admitted := false
	go func() {
		okAdmit, admErr := a.registerFoundationProviderRun(s, func() bool {
			admitted = true
			return true
		})
		if okAdmit {
			admitted = true
		}
		admitDone <- admErr
	}()

	select {
	case err := <-switchDone:
		releaseHandler()
		t.Fatalf("Store.Switch bypassed deletion serializer: %v", err)
	case err := <-admitDone:
		releaseHandler()
		t.Fatalf("pending runner admission bypassed deletion serializer: %v", err)
	case <-time.After(60 * time.Millisecond):
	}

	// Release handler lease; deletion completes and both competing operations are refused.
	releaseHandler()
	if err := <-deleteDone; err != nil {
		t.Fatalf("RemoveChat failed: %v", err)
	}
	if swErr := <-switchDone; !errors.Is(swErr, foundation.ErrChatDeleting) && !errors.Is(swErr, sql.ErrNoRows) {
		t.Fatalf("expected Store.Switch refusal after deletion, got %v", swErr)
	}
	if admErr := <-admitDone; !errors.Is(admErr, foundation.ErrChatDeleting) && !errors.Is(admErr, sql.ErrNoRows) {
		t.Fatalf("expected pending admission refusal after deletion, got %v", admErr)
	}
	if admitted {
		t.Fatal("pending runner admission should not have registered after deletion")
	}
}

func TestFoundationSwitchWinningBeforeDeletePreservesLiveRuntime(t *testing.T) {
	a, _ := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}
	before, err := store.Chat(ctx, s.ID())
	if err != nil {
		t.Fatal(err)
	}

	// Hold Store.Switch inside EndTurn so deletion serializes behind it with stale generation.
	inEndTurn := make(chan struct{})
	releaseSwitch := make(chan struct{})
	switchDone := make(chan error, 1)
	go func() {
		_, swErr := store.Switch(ctx, foundation.SwitchRequest{
			ChatID:             s.ID(),
			ExpectedGeneration: before.Generation,
			Provider:           "codex",
			Model:              "gpt-switched",
		}, foundation.SwitchHost{
			EndTurn: func(context.Context, foundation.Chat, bool) (func(), error) {
				close(inEndTurn)
				<-releaseSwitch
				return func() {}, nil
			},
			WriteExport: func(context.Context, foundation.Chat, int64, io.Writer) error { return nil },
			Allocate: func(context.Context, foundation.SwitchTarget) (foundation.ProviderSession, error) {
				return foundation.ProviderSession{ID: "ps-switched", ChatID: s.ID(), Provider: "codex", NativeID: "native-switched"}, nil
			},
			Activated: func(foundation.SwitchAttachment) {},
			Send: func(context.Context, foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
				return foundation.SwitchSendAccepted, nil
			},
		})
		switchDone <- swErr
	}()

	<-inEndTurn
	deleteDone := make(chan error, 1)
	go func() {
		deleteDone <- a.foundationExecuteDelete(ctx, s.ID(), before.Generation, false)
	}()

	select {
	case err := <-deleteDone:
		close(releaseSwitch)
		t.Fatalf("deletion ran while Store.Switch held serializer: %v", err)
	case <-time.After(60 * time.Millisecond):
	}

	close(releaseSwitch)
	if swErr := <-switchDone; swErr != nil {
		t.Fatalf("Store.Switch failed: %v", swErr)
	}
	if delErr := <-deleteDone; !errors.Is(delErr, foundation.ErrSwitchChanged) {
		t.Fatalf("expected ErrSwitchChanged after competing switch won, got %v", delErr)
	}
	if a.session(s.ID()) != s {
		t.Fatal("stale deletion detached live runtime after competing switch")
	}
	if s.Switching() {
		t.Fatal("stale deletion left Switching set on intact runtime")
	}
}

// The same checks of deletion as above, through Delete Chat, which on this branch moves
// the chat to the Recycle Bin.

// Removing a chat moves it to the Recycle Bin: a file where the export folder of the
// earlier erasure was kept does not matter, the chat is retained and hidden, the
// retention survives a restart, and the chat can be restored.
func TestFoundationRemoveRetainsTheChatAcrossARestartAndCanRestoreIt(t *testing.T) {
	a, store, root := openFoundationDeleteTestApp(t)
	ctx := context.Background()

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if err = os.WriteFile(filepath.Join(root, "history-exports"), []byte("obstruct export dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = a.RemoveChat(s.ID()); err != nil {
		t.Fatalf("removal failed: %v", err)
	}
	if entry, err := store.RecycleEntry(ctx, s.ID()); err != nil || entry.Phase != "retained" {
		t.Fatalf("the chat was not retained: %+v, %v", entry, err)
	}
	if _, err = store.Chat(ctx, s.ID()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("a removed chat stayed visible: %v", err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}

	// A fresh App and Store on the same root: the Recycle Bin entry is still there.
	a2, _ := providerTestApp(t)
	store2, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	a2.foundation = store2
	if entry, err := store2.RecycleEntry(ctx, s.ID()); err != nil || entry.Phase != "retained" {
		t.Fatalf("the retention did not survive the restart: %+v, %v", entry, err)
	}
	if result := a2.RestoreRemovedChat(s.ID()); result.Error != "" {
		t.Fatalf("the removed chat was not restored: %+v", result)
	}
	if _, err = store2.Chat(ctx, s.ID()); err != nil {
		t.Fatalf("the restored chat is not visible: %v", err)
	}
}

// A chat whose provider run is active is refused at once, with a sentence, and is
// left as it was: visible, with its session live and the run going. Once the run
// has ended, removing it moves it to the Recycle Bin.
func TestFoundationRemoveRefusesAChatWithAnActiveProviderRunAndLeavesItAlone(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store

	blocker := &blockingPromptConn{testProviderConnection: conn, entered: make(chan struct{}, 1), release: make(chan struct{})}
	initial := a.runtime.ProviderLocked("codex").Initialization()
	a.runtime.PutProviderLocked("codex", newTestProvider(blocker, initial))

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}
	if err = a.Send(s.ID(), "invented prompt held by barrier", nil, nil); err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	// No wait for the provider to start: a run the admission registered is seen by the
	// busy check as soon as Send has returned.
	err = a.RemoveChat(s.ID())
	if err == nil || !strings.Contains(err.Error(), "Wait for this chat") {
		close(blocker.release)
		t.Fatalf("a chat with an active run was not refused with a sentence: %v", err)
	}
	if _, err = store.Chat(ctx, s.ID()); err != nil {
		close(blocker.release)
		t.Fatalf("a refused chat was hidden: %v", err)
	}
	if _, err = store.RecycleEntry(ctx, s.ID()); !errors.Is(err, sql.ErrNoRows) {
		close(blocker.release)
		t.Fatalf("a refusal left a reservation: %v", err)
	}
	if live := a.session(s.ID()); live == nil || !live.Open() {
		close(blocker.release)
		t.Fatal("a refusal closed the chat")
	}

	close(blocker.release)
	deadline := time.Now().Add(5 * time.Second)
	for s.Working() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if err = a.RemoveChat(s.ID()); err != nil {
		t.Fatalf("RemoveChat failed after the run ended: %v", err)
	}
	if entry, err := store.RecycleEntry(ctx, s.ID()); err != nil || entry.Phase != "retained" {
		t.Fatalf("the chat was not retained: %+v, %v", entry, err)
	}
}

func TestFoundationRecycleExcludesConcurrentSwitchAndPendingAdmission(t *testing.T) {
	a, conn := providerTestApp(t)
	root := t.TempDir()
	ctx := context.Background()
	if err := foundation.InitFresh(ctx, root); err != nil {
		t.Fatal(err)
	}
	store, err := foundation.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	a.foundation = store

	info, err := a.NewSessionAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := a.session(info.ID)
	if s == nil {
		t.Fatal("expected live session")
	}

	// Hold an admitted incoming handler lease so deletion blocks inside DeleteChatWithLifecycle's drain callback.
	_, releaseHandler, ok := a.foundationAcquireIncoming(conn, s.NativeID())
	if !ok {
		t.Fatal("expected incoming handler admission")
	}

	deleteDone := make(chan error, 1)
	go func() {
		deleteDone <- a.RemoveChat(s.ID())
	}()

	deadline := time.Now().Add(2 * time.Second)
	for !s.FoundationSwitching() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.FoundationSwitching() {
		releaseHandler()
		t.Fatal("deletion did not enter drain under shared serializer")
	}

	// Competing Store.Switch and pending runner admission must both block behind deletion's serializer.
	switchDone := make(chan error, 1)
	go func() {
		_, swErr := store.Switch(ctx, foundation.SwitchRequest{
			ChatID:   s.ID(),
			Provider: "codex",
			Model:    "gpt-test",
		}, foundation.SwitchHost{
			EndTurn:     func(context.Context, foundation.Chat, bool) (func(), error) { return func() {}, nil },
			WriteExport: func(context.Context, foundation.Chat, int64, io.Writer) error { return nil },
			Allocate: func(context.Context, foundation.SwitchTarget) (foundation.ProviderSession, error) {
				return foundation.ProviderSession{ID: "ps-new", ChatID: s.ID(), Provider: "codex", NativeID: "native-new"}, nil
			},
			Activated: func(foundation.SwitchAttachment) {},
			Send: func(context.Context, foundation.SwitchDelivery) (foundation.SwitchSendStatus, error) {
				return foundation.SwitchSendAccepted, nil
			},
		})
		switchDone <- swErr
	}()

	admitDone := make(chan error, 1)
	admitted := false
	go func() {
		okAdmit, admErr := a.registerFoundationProviderRun(s, func() bool {
			admitted = true
			return true
		})
		if okAdmit {
			admitted = true
		}
		admitDone <- admErr
	}()

	select {
	case err := <-switchDone:
		releaseHandler()
		t.Fatalf("Store.Switch bypassed deletion serializer: %v", err)
	case err := <-admitDone:
		releaseHandler()
		t.Fatalf("pending runner admission bypassed deletion serializer: %v", err)
	case <-time.After(60 * time.Millisecond):
	}

	// Release handler lease; deletion completes and both competing operations are refused.
	releaseHandler()
	if err := <-deleteDone; err != nil {
		t.Fatalf("RemoveChat failed: %v", err)
	}
	if swErr := <-switchDone; !errors.Is(swErr, foundation.ErrChatDeleting) && !errors.Is(swErr, sql.ErrNoRows) {
		t.Fatalf("expected Store.Switch refusal after deletion, got %v", swErr)
	}
	if admErr := <-admitDone; !errors.Is(admErr, foundation.ErrChatDeleting) && !errors.Is(admErr, sql.ErrNoRows) {
		t.Fatalf("expected pending admission refusal after deletion, got %v", admErr)
	}
	if admitted {
		t.Fatal("pending runner admission should not have registered after deletion")
	}
}
