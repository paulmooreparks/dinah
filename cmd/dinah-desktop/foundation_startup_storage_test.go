package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

func startupStorageChat(t *testing.T, a *App, busWorkspace ...string) foundation.Chat {
	t.Helper()
	ctx := context.Background()
	c, err := a.foundation.CreateChat(ctx, foundation.Chat{ID: "startup-stable", Workspace: t.TempDir(), Title: "Invented startup chat"})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.foundation.AttachSession(ctx, foundation.ProviderSession{ID: "startup-attachment", ChatID: c.ID, Provider: "codex", NativeID: "invented-native"}); err != nil {
		t.Fatal(err)
	}
	busPath := c.Workspace
	if len(busWorkspace) > 0 {
		busPath = busWorkspace[0]
	}
	if busPath != "" {
		if err = a.busHost().With(func(b *bus.Bus) error { _, e := b.KnowSession(ctx, c.ID, busPath, c.Title); return e }); err != nil {
			t.Fatal(err)
		}
	}
	c, err = a.foundation.Chat(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func fencedStartupRecord(c foundation.Chat) pausedRecord {
	return pausedRecord{Run: "invented-fenced-startup", Chats: []pausedChat{{Chat: c.ID, Bus: c.ID, Title: c.Title, Cwd: c.Workspace, Told: true, FoundationSession: c.ActiveSessionID, FoundationGeneration: c.Generation}}}
}

func TestFoundationStartupStorageRestartFencesAndIdempotence(t *testing.T) {
	for _, mode := range []string{"current", "generation", "attachment", "missing", "deleting", "recipient", "workspace", "unregistered", "run", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			a, store, root := openFoundationDeleteTestApp(t)
			var busWorkspace []string
			if mode == "workspace" {
				busWorkspace = []string{t.TempDir()}
			}
			if mode == "unregistered" {
				busWorkspace = []string{""}
			}
			c := startupStorageChat(t, a, busWorkspace...)
			r := fencedStartupRecord(c)
			ctx := context.Background()
			switch mode {
			case "generation":
				r.Chats[0].FoundationGeneration++
			case "attachment":
				r.Chats[0].FoundationSession = "invented-old-attachment"
			case "missing":
				if err := store.DeleteChat(ctx, c.ID, c.Generation); err != nil {
					t.Fatal(err)
				}
			case "deleting":
				db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				if _, err = db.Exec("UPDATE chats SET deleting=1 WHERE id=?", c.ID); err != nil {
					t.Fatal(err)
				}
			case "recipient":
				r.Chats[0].Bus = "invented-legacy-recipient"
			case "run":
				r.Run = ""
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if err := writePaused(r); err != nil {
				t.Fatal(err)
			}
			err := a.resumeFoundationPaused(ctx, true)
			if mode == "current" {
				if err != nil || len(readPaused().Chats) != 0 || waiting(t, a, c.ID) != 1 {
					t.Fatal("valid restart did not queue once", err)
				}
				if err = writePaused(r); err != nil {
					t.Fatal(err)
				}
				if err = a.resumeFoundationPaused(ctx, true); err != nil || waiting(t, a, c.ID) != 1 {
					t.Fatal("restart retry duplicated or changed its result", err)
				}
			} else if err == nil || len(readPaused().Chats) != 1 || waiting(t, a, c.ID) != 0 {
				t.Fatal("stale restart was consumed or delivered", mode, err)
			}
		})
	}
}

func TestFoundationStartupStorageRecordsCurrentAttachment(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	s := sessionhost.NewConversation(sessionhost.Identity{ID: c.ID, ProviderSessionID: c.ActiveSessionID, Provider: "codex", NativeID: "invented-native", Cwd: c.Workspace}, sessionhost.InitialActivity{Open: true, Working: true}, false, false)
	a.runtime.PutConversationLocked(s.ID(), s)
	r, err := a.notePaused(map[string]bool{c.ID: true})
	if err != nil || len(r.Chats) != 1 || r.Chats[0].FoundationSession != c.ActiveSessionID || r.Chats[0].FoundationGeneration != c.Generation {
		t.Fatal("record lost attachment fence", r, err)
	}
}

func TestFoundationStartupStorageQueueRetainsUnknownAndDiscardsTombstone(t *testing.T) {
	a, _, root := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	for _, id := range []string{c.ID, "invented-unknown"} {
		a.queueStore.AppendFile(id, []sessionhost.StoredPrompt{{ID: "invented-queue", Text: "Unsent input"}})
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "foundation.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE chats SET deleting=1 WHERE id=?", c.ID); err != nil {
		t.Fatal(err)
	}
	a.queueRestorer().Sweep()
	known, err := a.queueStore.Load(c.ID)
	if err != nil || len(known) != 0 {
		t.Fatal("tombstone queue retained", known, err)
	}
	unknown, err := a.queueStore.Load("invented-unknown")
	if err != nil || len(unknown) != 1 {
		t.Fatal("unknown-format queue changed", unknown, err)
	}
}

func TestFoundationStartupStorageRuntimeReleaseDoesNotReadLegacyHistory(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	s := sessionhost.NewConversation(sessionhost.Identity{ID: c.ID, ProviderSessionID: c.ActiveSessionID, Cwd: c.Workspace}, sessionhost.InitialActivity{Open: true}, false, false)
	a.runtime.PutConversationLocked(s.ID(), s)
	a.transcriptCapture().Initialize(s, false)
	if err := os.MkdirAll(filepath.Dir(transcriptPath(c.ID)), 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := []byte("invented invalid legacy history must remain untouched")
	if err := os.WriteFile(transcriptPath(c.ID), sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	a.releaseChatHistories(time.Now(), true)
	a.releaseIdleChatHistories(time.Now().Add(time.Hour))
	got, err := os.ReadFile(transcriptPath(c.ID))
	if err != nil || string(got) != string(sentinel) || s.ReleaseStartupHistoryReport() != "unmanaged" {
		t.Fatal("runtime cleanup used legacy capture", err)
	}
}

func TestFoundationStartupStorageStopJoinsInitialAndSweep(t *testing.T) {
	for _, phase := range []string{"initial", "sweep"} {
		t.Run(phase, func(t *testing.T) {
			entered, release := make(chan struct{}), make(chan struct{})
			block := func() { close(entered); <-release }
			initial := func(context.Context) {}
			sweep := func() {}
			if phase == "initial" {
				initial = func(context.Context) { block() }
			} else {
				sweep = block
			}
			stop := startFoundationStorageLoop(context.Background(), initial, sweep, time.Millisecond)
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("owned phase did not start")
			}
			joined := make(chan struct{})
			go func() { stop(); close(joined) }()
			select {
			case <-joined:
				t.Fatal("stop did not join active phase")
			default:
			}
			close(release)
			select {
			case <-joined:
			case <-time.After(time.Second):
				t.Fatal("stop did not finish")
			}
			stop()
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var calls atomic.Int32
	stop := startFoundationStorageLoop(ctx, func(context.Context) { calls.Add(1) }, func() { calls.Add(1) }, time.Hour)
	stop()
	if calls.Load() != 0 {
		t.Fatal("cancelled service began work")
	}
}

func TestFoundationStartupStorageFacadeJoinsAndRefusesCancelledStart(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	if err := writePaused(fencedStartupRecord(c)); err != nil {
		t.Fatal(err)
	}
	stop, err := a.startFoundationStorageServices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	deadline := time.Now().Add(2 * time.Second)
	for waiting(t, a, c.ID) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if waiting(t, a, c.ID) != 1 {
		t.Fatal("facade did not perform fenced resume")
	}
	stop()
	stop()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = a.startFoundationStorageServices(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled startup accepted", err)
	}
}

func TestFoundationStartupStorageRejectsUnfencedRestart(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	r := pausedRecord{Run: "invented-startup", Chats: []pausedChat{{Chat: c.ID, Bus: c.ID, Title: c.Title, Cwd: c.Workspace, Told: true}}}
	if err := writePaused(r); err != nil {
		t.Fatal(err)
	}
	a.resumePaused(true)
	if got := readPaused(); len(got.Chats) != 1 {
		t.Fatal("unfenced restart record was consumed", got)
	}
	if got := waiting(t, a, c.ID); got != 0 {
		t.Fatal("unfenced restart was sent", got)
	}
}

func TestFoundationStartupStorageQueueIgnoresLegacyDeletion(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	if err := writeTranscript(&conversationTranscript{SessionID: c.ID, Workspace: c.Workspace, Deleted: true}); err != nil {
		t.Fatal(err)
	}
	a.queueStore.AppendFile(c.ID, []sessionhost.StoredPrompt{{ID: "invented-queued", Text: "Retain unsent input"}})
	a.queueRestorer().Sweep()
	queued, err := a.queueStore.Load(c.ID)
	if err != nil || len(queued) != 1 {
		t.Fatal("legacy deletion changed the durable chat queue", queued, err)
	}
	s := sessionhost.NewConversation(sessionhost.Identity{ID: c.ID, ProviderSessionID: c.ActiveSessionID, Cwd: c.Workspace}, sessionhost.InitialActivity{Open: true}, false, false)
	a.queueRestorer().Restore(s)
	if s.QueueCount() != 1 {
		t.Fatal("unsent stable queue was not restored")
	}
}

func TestFoundationStartupStorageRestartNoticeUsesDurableWorkspace(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "current", true: "missing"}[missing], func(t *testing.T) {
			a, store, _ := openFoundationDeleteTestApp(t)
			c := startupStorageChat(t, a)
			legacy := t.TempDir()
			if err := writeTranscript(&conversationTranscript{SessionID: c.ID, Workspace: legacy}); err != nil {
				t.Fatal(err)
			}
			r := fencedStartupRecord(c)
			r.Chats[0].Cwd = ""
			if err := writeRestartAwaiting(r); err != nil {
				t.Fatal(err)
			}
			if missing {
				if err := store.DeleteChat(t.Context(), c.ID, c.Generation); err != nil {
					t.Fatal(err)
				}
			}
			a.restartChatOpened(c.ID, "", errors.New("invented reopen refusal"))
			if missing {
				data, err := os.ReadFile(restartAwaitingPath())
				if err != nil {
					t.Fatal(err)
				}
				var kept pausedRecord
				if json.Unmarshal(data, &kept) != nil || len(kept.Chats) != 1 || kept.Chats[0].Chat != c.ID {
					t.Fatal("unresolved restart outcome was consumed")
				}
				return
			}
			notes, err := readNotifications()
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, n := range notes.Items {
				for _, ref := range n.Chats {
					if ref.ID == c.ID {
						found = true
						want := c.Workspace
						if missing {
							want = ""
						}
						if ref.Cwd != want {
							t.Fatal("restart notice used legacy workspace", ref.Cwd, want)
						}
					}
				}
			}
			if !found {
				t.Fatal("missing restart review notification")
			}
		})
	}
}

func TestFoundationStartupStorageFoldersUseDurableMetadata(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	legacy := t.TempDir()
	if err := writeTranscript(&conversationTranscript{SessionID: "invented-legacy-only", Workspace: legacy}); err != nil {
		t.Fatal(err)
	}
	folders := a.knownChatFolders()
	if !slices.Contains(folders, c.Workspace) || slices.Contains(folders, legacy) {
		t.Fatal("folder projection used legacy history", folders)
	}
}

// A chat whose resume is refused stays in the record with its own restart's
// label, and the record's label is cleared, so that the next restart writes
// down its chats under a label of its own. On 7 December 2026 two chats refused
// on 6 December kept the record's label, the next restart added to that record,
// and its chats were told to carry on under the earlier restart's label, which
// the bus would have treated as already sent for a chat told under it before.
func TestARefusedResumeKeepsItsOwnRunAndFreesTheRecord(t *testing.T) {
	a, _, _ := openFoundationDeleteTestApp(t)
	c := startupStorageChat(t, a)
	r := fencedStartupRecord(c)
	r.Run = "invented-earlier-run"
	r.Chats[0].FoundationGeneration++ // refused: the chat changed since it was written down
	if err := writePaused(r); err != nil {
		t.Fatal(err)
	}
	if err := a.resumeFoundationPaused(context.Background(), true); err == nil {
		t.Fatal("the stale entry was not refused")
	}
	kept := readPaused()
	if len(kept.Chats) != 1 || kept.Chats[0].Run != "invented-earlier-run" || kept.Run != "" {
		t.Fatalf("after the resume pass the record is %+v; want the refused chat under its own run and no record run", kept)
	}
	s := sessionhost.NewConversation(sessionhost.Identity{ID: c.ID, ProviderSessionID: c.ActiveSessionID, Provider: "codex", NativeID: "invented-native", Cwd: c.Workspace}, sessionhost.InitialActivity{Open: true, Working: true}, false, false)
	a.runtime.PutConversationLocked(s.ID(), s)
	next, err := a.notePaused(nil)
	if err != nil || next.Run == "" || next.Run == "invented-earlier-run" {
		t.Fatalf("the next restart reused the earlier label: %+v %v", next, err)
	}
}
