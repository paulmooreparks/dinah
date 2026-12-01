package sessionhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"studio/internal/acp"
)

func TestStartupHistoryReleasePreservesSafetyWithoutIdleAge(t *testing.T) {
	s, _, mu, _ := idleHistoryFixture(t)
	if got := s.ReleaseIdleHistoryReport(time.Now()); got != "recent_access" {
		t.Fatalf("ordinary idle age changed: %s", got)
	}
	release, err := s.AcquireHistory()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.ReleaseStartupHistoryReport(); got != "leased" {
		t.Fatalf("startup released a reader: %s", got)
	}
	release()
	s.mu.Lock()
	s.activity.queued = []Prompt{{}}
	s.mu.Unlock()
	if got := s.ReleaseStartupHistoryReport(); got != "pending_prompt_or_steer" {
		t.Fatalf("startup released queued work: %s", got)
	}
	s.mu.Lock()
	s.activity.queued = nil
	s.mu.Unlock()
	if got := s.ReleaseStartupHistoryReport(); got != "released" {
		t.Fatal(got)
	}
	tr, err := s.ReadHistory(mu)
	if err != nil || len(tr.Messages) != 1 || tr.Messages[0].Text != "retained message" {
		t.Fatalf("startup reload lost saved content: %v", err)
	}
}

func TestMetadataNotificationsLeaveReleasedHistoryUnloaded(t *testing.T) {
	s, capture, mu, _ := idleHistoryFixture(t)
	if got := s.ReleaseStartupHistoryReport(); got != "released" {
		t.Fatal(got)
	}
	s.residency.read = func(string, string) (*Transcript, error) {
		t.Fatal("metadata read history")
		return nil, errors.New("unexpected read")
	}
	h, _, _ := handlerFixture(t)
	h.host.LookupConversation = func(string) *Conversation { return s }
	h.host.RecordConversationUpdate = capture.RecordUpdateLogged
	h.host.ReplayBoundary = func(*Conversation, string) { t.Fatal("metadata ended replay") }
	options, commands, title := false, false, false
	h.host.SetOptions = func(_ *Conversation, _ []acp.ConfigOption) error { options = true; return nil }
	h.host.SetCommands = func([]Command) { commands = true }
	h.host.ResolveTitle = func(_, value string) string { title = true; return value }
	h.host.PublishBusTitle = func(*Conversation) {}
	h.host.Emit = func(string, any) {}
	for _, update := range []string{
		`{"sessionUpdate":"config_option_update","configOptions":[]}`,
		`{"sessionUpdate":"available_commands_update","availableCommands":[]}`,
		`{"sessionUpdate":"session_info_update","title":"changed title"}`,
	} {
		notifyHandler(h, update)
	}
	mu.Lock()
	resident := s.history.saved != nil || !s.residency.unloaded
	mu.Unlock()
	if resident || !options || !commands || !title || s.Title() != "changed title" {
		t.Fatalf("metadata delivery/residency mismatch: %t %t %t %t", resident, options, commands, title)
	}
	s.residency.read = ReadTranscript
	capture.RecordUpdateLogged(s, json.RawMessage(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"late visible text"}}`), false)
	tr, err := s.ReadHistory(mu)
	if err != nil || len(tr.Messages) < 2 || tr.Messages[len(tr.Messages)-1].Text != "late visible text" {
		t.Fatalf("content update did not reload and apply: %v", err)
	}
}

func idleHistoryFixture(t *testing.T) (*Conversation, *TranscriptCapture, *sync.Mutex, string) {
	t.Helper()
	dir := t.TempDir()
	mu := new(sync.Mutex)
	s := NewConversation(Identity{ID: "idle", Provider: "test", Cwd: dir}, InitialActivity{Open: true}, false, false)
	c := NewTranscriptCapture(mu, TranscriptCaptureHost{
		StateDir:    func() string { return dir },
		VisibleText: func(s string) string { return s },
		RedactText:  func(s string) string { return s },
	})
	c.Initialize(s, false)
	c.RecordMessage(s, "you", "retained message", false, false)
	c.CommitTurn(s, map[string]any{"sessionId": s.ID(), "stopReason": "end_turn"})
	return s, c, mu, dir
}

func expireHistory(t *testing.T, s *Conversation, mu *sync.Mutex) time.Time {
	t.Helper()
	now := time.Now()
	mu.Lock()
	s.residency.lastAccess.Store(now.Add(-IdleHistoryAfter).Sub(idleHistoryClock).Nanoseconds())
	mu.Unlock()
	return now
}

func TestIdleHistoryRoundTripPreservesFileAndFence(t *testing.T) {
	s, _, mu, dir := idleHistoryFixture(t)
	before, err := os.ReadFile(TranscriptPath(dir, s.ID()))
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	want := s.HistorySavedLocked()
	through, live := s.history.ThroughLocked()
	mu.Unlock()
	if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("eligible history was retained")
	}
	mu.Lock()
	if s.history.saved != nil || s.history.replay != nil || s.history.tools != nil || s.history.messages != nil {
		t.Fatal("eviction retained a transcript or its indexes")
	}
	mu.Unlock()
	got, err := s.ReadHistory(mu)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("reload differs: %v", err)
	}
	mu.Lock()
	afterThrough, afterLive := s.history.ThroughLocked()
	mu.Unlock()
	if through != afterThrough || live != afterLive {
		t.Fatal("reload changed stream fence")
	}
	after, err := os.ReadFile(TranscriptPath(dir, s.ID()))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("reload rewrote the saved file")
	}
}

func TestIdleHistoryLeasePreventsEviction(t *testing.T) {
	s, _, mu, _ := idleHistoryFixture(t)
	release, err := s.AcquireHistory()
	if err != nil {
		t.Fatal(err)
	}
	if s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("evicted a leased transcript")
	}
	release()
	release()
	if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("released lease still pins history")
	}
}

func TestIdleHistoryRefusesUnreconstructibleState(t *testing.T) {
	cases := map[string]func(*Conversation){
		"working":     func(s *Conversation) { s.activity.working = true },
		"queued":      func(s *Conversation) { s.activity.queued = []Prompt{{}} },
		"steering":    func(s *Conversation) { s.activity.steer = &Prompt{} },
		"carrying":    func(s *Conversation) { s.activity.carrying = []Prompt{{}} },
		"replaying":   func(s *Conversation) { s.details.replaying = true },
		"restoring":   func(s *Conversation) { s.details.restoringOptions = true },
		"configuring": func(s *Conversation) { s.details.configuring = true },
		"capture":     func(s *Conversation) { s.turns.capture = &Prompt{} },
		"pending":     func(s *Conversation) { s.turns.pending = []PendingSteer{{}} },
		"dirty":       func(s *Conversation) { s.history.dirty = true },
		"failed save": func(s *Conversation) { s.history.err = errors.New("write refused") },
		"incomplete":  func(s *Conversation) { s.history.saved.Complete = false },
		"replay copy": func(s *Conversation) { s.history.replay = &Transcript{} },
		"unfinished tool": func(s *Conversation) {
			s.history.tools = map[*Transcript]map[string]*toolRow{s.history.saved: {"call": {status: "in_progress"}}}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s, _, mu, _ := idleHistoryFixture(t)
			now := expireHistory(t, s, mu)
			mu.Lock()
			s.mu.Lock()
			change(s)
			s.mu.Unlock()
			mu.Unlock()
			if s.ReleaseIdleHistory(now) {
				t.Fatal("evicted active or unpersisted history")
			}
		})
	}
}

func TestIdleHistoryConcurrentReadersShareReloadedTranscript(t *testing.T) {
	s, _, mu, _ := idleHistoryFixture(t)
	if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("history did not unload")
	}
	var group sync.WaitGroup
	for range 20 {
		group.Add(1)
		go func() {
			defer group.Done()
			release, err := s.AcquireHistory()
			if err != nil {
				t.Error(err)
				return
			}
			defer release()
			mu.Lock()
			if len(s.history.saved.Messages) != 1 {
				t.Error("reload lost the message")
			}
			mu.Unlock()
		}()
	}
	group.Wait()
	mu.Lock()
	defer mu.Unlock()
	if s.residency.state.Load() != 0 || s.residency.unloaded {
		t.Fatal("reload ownership leaked")
	}
}

func TestIdleHistoryMissingFileDoesNotBecomeEmptyCapture(t *testing.T) {
	s, c, mu, dir := idleHistoryFixture(t)
	if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("history did not unload")
	}
	if err := os.Remove(TranscriptPath(dir, s.ID())); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadHistory(mu); err == nil {
		t.Fatal("missing history was accepted")
	}
	if logged := c.RecordUpdateLogged(s, []byte(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"late"}}`), true); logged != nil {
		t.Fatal("failed capture acknowledged an update")
	}
	mu.Lock()
	defer mu.Unlock()
	if s.history.saved != nil || !s.residency.unloaded || s.history.err == nil {
		t.Fatal("reload failure became a fresh transcript")
	}
}

func TestIdleHistoryRestoresCompletedToolIndexes(t *testing.T) {
	for _, snapshot := range []bool{false, true} {
		t.Run(map[bool]string{false: "merged", true: "snapshot"}[snapshot], func(t *testing.T) {
			s, capture, mu, dir := idleHistoryFixture(t)
			record := func(status, text string, initial bool) {
				mu.Lock()
				defer mu.Unlock()
				if snapshot {
					s.history.RecordSnapshotToolLocked(false, s.ID(), "call", initial || terminalToolStatus(status), "tool", status, []string{text}, false, func(s string) string { return s })
				} else {
					s.history.RecordToolLocked(false, s.ID(), "call", initial, "tool", status, []string{text}, false)
				}
			}
			record("in_progress", "first", true)
			record("completed", "complete", false)
			capture.CommitTurn(s, map[string]any{"sessionId": s.ID()})
			mu.Lock()
			want := s.HistorySavedLocked()
			position, retired := s.history.retiredTools["call"]
			if !retired || len(s.history.tools[s.history.saved]) != 0 {
				t.Fatal("finished call retained an accumulator")
			}
			mu.Unlock()
			if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
				t.Fatal("finished tool prevented eviction")
			}
			release, err := s.AcquireHistory()
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			mu.Lock()
			got := s.HistorySavedLocked()
			if !reflect.DeepEqual(got, want) || s.history.retiredTools["call"] != position {
				t.Fatal("retirement or reload changed visible rows or positions")
			}
			mu.Unlock()
			record("completed", "late completed snapshot", false)
			capture.CommitTurn(s, map[string]any{"sessionId": s.ID()})
			tr, err := ReadTranscript(dir, s.ID())
			if err != nil || len(tr.Messages) == 0 {
				t.Fatalf("late update lost capture: %v", err)
			}
		})
	}
}

func TestIdleHistoryReloadDoesNotHoldSharedMutexOrLoseUpdate(t *testing.T) {
	s, capture, mu, _ := idleHistoryFixture(t)
	if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("history did not unload")
	}
	entered, proceed := make(chan struct{}), make(chan struct{})
	s.residency.gate.Lock()
	s.residency.read = func(dir, id string) (*Transcript, error) { close(entered); <-proceed; return ReadTranscript(dir, id) }
	s.residency.gate.Unlock()
	readDone := make(chan error, 1)
	go func() { _, err := s.ReadHistory(mu); readDone <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("reload did not start")
	}
	if !mu.TryLock() {
		close(proceed)
		t.Fatal("disk read holds shared transcript mutex")
	}
	mu.Unlock()
	updateDone := make(chan *LoggedEvent, 1)
	go func() {
		updateDone <- capture.RecordUpdateLogged(s, []byte(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"late output"}}`), true)
	}()
	close(proceed)
	select {
	case err := <-readDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("reload did not finish")
	}
	select {
	case event := <-updateDone:
		if event == nil {
			t.Fatal("late update was not captured")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("capture did not join reload")
	}
	mu.Lock()
	defer mu.Unlock()
	if got := s.history.saved.Messages[len(s.history.saved.Messages)-1].Text; got != "late output" {
		t.Fatalf("late output=%q", got)
	}
}

func TestIdleHistoryOldTranscriptBecomesUnreachable(t *testing.T) {
	s, _, mu, _ := idleHistoryFixture(t)
	collected := markIdleHistoryFinalizer(s, mu)
	if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("history did not unload")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		select {
		case <-collected:
			runtime.KeepAlive(s)
			return
		default:
			runtime.Gosched()
		}
	}
	runtime.KeepAlive(s)
	t.Fatal("eviction retained the old transcript")
}

func markIdleHistoryFinalizer(s *Conversation, mu *sync.Mutex) <-chan struct{} {
	done := make(chan struct{})
	mu.Lock()
	runtime.SetFinalizer(s.history.saved, func(*Transcript) { close(done) })
	mu.Unlock()
	return done
}

func TestIdleHistoryLeasedFastPathTakesNeitherSharedLockNorGate(t *testing.T) {
	s, _, mu, _ := idleHistoryFixture(t)
	release, err := s.AcquireHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	s.residency.gate.Lock()
	mu.Lock()
	done := make(chan error, 1)
	go func() {
		inner, err := s.AcquireHistory()
		if err == nil {
			inner()
		}
		done <- err
	}()
	select {
	case err := <-done:
		mu.Unlock()
		s.residency.gate.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		mu.Unlock()
		s.residency.gate.Unlock()
		t.Fatal("retaining a resident lease waited for the owner gate or shared transcript mutex")
	}
}

func TestIdleHistoryPeekKeepsReleasedStateAndIdleClock(t *testing.T) {
	s, _, mu, _ := idleHistoryFixture(t)
	if !s.ReleaseIdleHistory(expireHistory(t, s, mu)) {
		t.Fatal("history did not unload")
	}
	before := s.residency.lastAccess.Load()
	tr, err := s.PeekHistory(mu)
	if err != nil || len(tr.Messages) != 1 {
		t.Fatalf("peek failed: %v", err)
	}
	if s.residency.lastAccess.Load() != before || s.ReleaseIdleHistoryReport(time.Now().Add(6*time.Minute)) != "already_released" {
		t.Fatal("read-only access made the chat resident")
	}
}
