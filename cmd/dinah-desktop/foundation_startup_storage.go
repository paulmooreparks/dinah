package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"studio/internal/bus"
	"studio/internal/foundation"
	"studio/internal/layout"
	"studio/internal/statefile"
)

// The deferred startup owner must join this callback before closing the bus,
// queues, notification store or foundation database. It owns no provider run.
func (a *App) startFoundationStorageServices(parent context.Context) (func(), error) {
	if a.foundation == nil || a.queueStore == nil {
		return nil, errors.New("foundation storage services require open chat and queue stores")
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	joinDisplay, err := a.startFoundationDisplay(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	joinReclamation := a.foundation.StartHistoryReclamation(ctx, nil, func(id string, err error) {
		logf("core", "warning", "retained history reclamation failed for %s: %v", id, err)
	})
	a.startupHistory.start(ctx, startupHistorySettleDelay, func() {
		a.traceFoundationStorageWork("storageStartupResidentRelease", func() { a.releaseChatHistories(time.Now(), true) })
	})
	join := startFoundationStorageLoop(ctx, func(ctx context.Context) {
		a.traceFoundationStorageWork("storageInitial", func() {
			a.traceFoundationStorageWork("storageResume", func() {
				if err := a.resumeFoundationPaused(ctx, true); err != nil {
					logf("core", "warning", "resuming paused chats: %v", err)
				}
			})
			if ctx.Err() == nil {
				a.traceFoundationStorageWork("storageQueueSweep", func() { a.queueRestorer().Sweep() })
			}
		})
	}, func() {
		a.traceFoundationStorageWork("storageIdleResidentRelease", func() { a.releaseIdleChatHistories(time.Now()) })
	}, time.Minute)
	var once sync.Once
	return func() {
		once.Do(func() { cancel(); join(); joinDisplay(); joinReclamation(); a.startupHistory.stop() })
	}, nil
}

// Diagnostic receipts retain the first start/end for each named phase. Publish
// both edges so asynchronous work that outlasts readiness remains observable.
func (a *App) traceFoundationStorageWork(name string, work func()) {
	probe := a.startupServiceProbe()
	if probe == nil || !probe.phaseLogs && !probe.serviceTimings {
		work()
		return
	}
	publish := func(edge string) {
		probe.mark(name + edge)
		if probe.serviceTimings {
			if err := probe.write(); err != nil {
				logf("core", "warning", "storage timing receipt could not be updated: %v", err)
			}
		}
	}
	publish("Started")
	defer publish("Completed")
	work()
}

func startFoundationStorageLoop(parent context.Context, initial func(context.Context), sweep func(), interval time.Duration) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if ctx.Err() != nil {
			return
		}
		initial(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if ctx.Err() == nil {
					sweep()
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (a *App) foundationQueueHead(id string) string {
	if _, err := a.foundation.Chat(context.Background(), id); err == nil {
		return id
	}
	return ""
}

func (a *App) foundationQueueDeleted(id string) bool {
	_, err := a.foundation.Chat(context.Background(), id)
	// Unknown files may belong to another format. Retain them without loading
	// legacy history or inventing a durable deletion decision.
	return errors.Is(err, foundation.ErrChatDeleting)
}

func (a *App) foundationRestartTarget(ctx context.Context, c pausedChat) (foundation.Chat, error) {
	if c.Chat == "" || c.FoundationSession == "" || c.FoundationGeneration < 1 {
		return foundation.Chat{}, errors.New("the restart record has no current attachment fence")
	}
	chat, err := a.foundation.Chat(ctx, c.Chat)
	if err != nil {
		return chat, err
	}
	root, current, err := a.foundation.ContinuationIdentity(ctx, c.Chat)
	if err != nil {
		return chat, err
	}
	if root != c.Bus || current != c.Chat {
		return chat, foundation.ErrSwitchChanged
	}
	if chat.ActiveSessionID != c.FoundationSession || chat.Generation != c.FoundationGeneration {
		return chat, foundation.ErrSwitchChanged
	}
	attachment, err := a.foundation.Session(ctx, chat.ActiveSessionID)
	if err != nil {
		return chat, err
	}
	if attachment.ChatID != chat.ID || attachment.NativeID == "" {
		return chat, errors.New("the restart attachment has no native owner")
	}
	if s := a.session(chat.ID); s != nil && s.ProviderSessionID() != chat.ActiveSessionID {
		return chat, foundation.ErrSwitchChanged
	}
	return chat, nil
}

func (a *App) resumeFoundationPaused(ctx context.Context, restarted bool) error {
	pausedMu.Lock()
	defer pausedMu.Unlock()
	r := readPaused()
	if len(r.Chats) == 0 {
		return nil
	}
	left := []pausedChat{}
	var result error
	for i, entry := range r.Chats {
		if err := ctx.Err(); err != nil {
			left = append(left, r.Chats[i:]...)
			result = errors.Join(result, err)
			break
		}
		if !restarted && !entry.Told {
			continue
		}
		chat, err := a.foundationRestartTarget(ctx, entry)
		run := r.runOf(entry)
		if run == "" {
			err = errors.New("the restart record has no run identity")
		}
		if err == nil {
			entry.Title, entry.Cwd = chat.Title, chat.Workspace
			if restarted {
				if s := a.session(chat.ID); s == nil || !s.Open() {
					own := r
					own.Run = run
					err = keepFoundationRestartAwaiting(own, entry)
				}
			}
		}
		if err == nil {
			err = a.busHost().With(func(b *bus.Bus) error {
				known, e := b.Session(ctx, chat.ID)
				if e != nil {
					return e
				}
				if !layout.SamePath(known.WorkspacePath, chat.Workspace) {
					return errors.New("the restart recipient belongs to another workspace")
				}
				// Recheck after bus lookup. Delivery still goes through ordinary
				// current-attachment admission; this is no permission to replay.
				if _, e = a.foundationRestartTarget(ctx, entry); e != nil {
					return e
				}
				_, e = b.EnqueueResult(ctx, "restart-resume:"+run+":"+chat.ID, chat.ID, resumeText(entry, restarted, r.WithoutUpdate))
				return e
			})
		}
		if err != nil {
			left = append(left, entry)
			result = errors.Join(result, err)
			if ctx.Err() == nil {
				result = errors.Join(result, a.keepFoundationRestartRefusal(run, entry))
			}
		}
	}
	return errors.Join(result, writePaused(keepLeft(r, left)))
}

func keepFoundationRestartAwaiting(r pausedRecord, entry pausedChat) error {
	awaiting := pausedRecord{Run: r.Run, WithoutUpdate: r.WithoutUpdate}
	data, err := statefile.ReadRegular(restartAwaitingPath())
	if err == nil {
		if json.Unmarshal(data, &awaiting) != nil {
			return errors.New("an earlier restart outcome still needs review")
		}
		// A record whose chats have all been handled is finished, and this restart
		// starts a new one. One that still has a chat awaiting its first open is kept.
		if awaiting.Run != r.Run {
			if len(awaiting.Chats) != 0 {
				return errors.New("an earlier restart outcome still needs review")
			}
			awaiting = pausedRecord{Run: r.Run, WithoutUpdate: r.WithoutUpdate}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, c := range awaiting.Chats {
		if c.Chat == entry.Chat {
			return nil
		}
	}
	awaiting.Chats = append(awaiting.Chats, entry)
	return writeRestartAwaiting(awaiting)
}

func (a *App) keepFoundationRestartRefusal(run string, c pausedChat) error {
	sum := sha256.Sum256([]byte(run + "\x00" + c.Chat))
	n, fresh, err := a.saveNotification(Notification{
		ID: fmt.Sprintf("restart-review-%x", sum[:12]), Kind: "app", Severity: "warning",
		// Paul's wording, approved 7 December 2026 (docs/design/restart-any-time.md).
		Title: "Not Resumed After Restart", Body: "This chat was working when " + product.Name + " restarted and was not told to carry on.",
		Chats: []BusChatRef{{ID: c.Chat, Cwd: c.Cwd, Title: c.Title}},
	})
	if err == nil && fresh {
		a.emit("notifications:added", n)
	}
	return err
}
