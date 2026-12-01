package sessionhost

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"studio/internal/acp"
)

func TestHistoryResidencyReportNeverLoadsOrChangesAccess(t *testing.T) {
	c, _, _, dir := idleHistoryFixture(t)
	if reason := c.ReleaseStartupHistoryReport(); reason != "released" {
		t.Fatal(reason)
	}
	c.residency.read = func(string, string) (*Transcript, error) {
		t.Error("diagnostics loaded history")
		return nil, errors.New("forbidden")
	}
	if err := os.Remove(TranscriptPath(dir, c.ID())); err != nil {
		t.Fatal(err)
	}
	access, state := c.residency.lastAccess.Load(), c.residency.state.Load()
	r := c.HistoryResidencyReport(time.Now())
	if r.State != "unloaded" || r.Coverage.RowCountsKnown {
		t.Fatalf("unloaded observation: %+v", r)
	}
	if c.residency.lastAccess.Load() != access || c.residency.state.Load() != state || c.history.saved != nil {
		t.Fatal("diagnostics changed residency")
	}
}

func TestHistoryResidencyReportDoesNotWaitForOwners(t *testing.T) {
	c, _, mu, _ := idleHistoryFixture(t)
	for name, owner := range map[string]*sync.Mutex{"gate": &c.residency.gate, "transcript": mu, "conversation": &c.mu} {
		t.Run(name, func(t *testing.T) {
			owner.Lock()
			defer owner.Unlock()
			done := make(chan HistoryResidencyRecord, 1)
			go func() { done <- c.HistoryResidencyReport(time.Now()) }()
			select {
			case r := <-done:
				if r.State != "busy" || !r.Coverage.Partial {
					t.Fatalf("busy owner: %+v", r)
				}
			case <-time.After(time.Second):
				t.Fatal("diagnostics waited for an owner")
			}
		})
	}
}

func TestHistoryResidencyReportHasNoContent(t *testing.T) {
	c, _, mu, _ := idleHistoryFixture(t)
	secret := "INVENTED_PRIVATE_PAYLOAD_DO_NOT_RETURN"
	mu.Lock()
	c.history.saved.Messages = append(c.history.saved.Messages, ConversationMessage{
		Role: "tool", Text: secret, Images: []acp.ContentBlock{{Type: "image", Data: secret, URI: secret, Resource: &acp.EmbeddedResource{Text: secret, Blob: secret}}},
		Delivered: &DeliveredMessage{Prompt: secret, From: secret, Workspace: secret},
	})
	c.history.saved.Workspace, c.history.saved.Summary = secret, secret
	c.history.err = errors.New(secret)
	mu.Unlock()
	r := c.HistoryResidencyReport(time.Now())
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), secret) {
		t.Fatal("diagnostics disclosed content")
	}
	if r.State != "loaded" || r.EstimatedPayloadBytes < uint64(len(secret)) || r.EstimatedContainerBytes == 0 {
		t.Fatalf("missing accounting: %+v", r)
	}
	if !containsReason(r.HoldReasons, "capture_error") || !containsReason(r.HoldReasons, "legacy_or_unsupported_tool_layout") {
		t.Fatalf("hold reasons: %v", r.HoldReasons)
	}
}

func TestHistoryResidencyLargeHistoryUsesBoundedInspection(t *testing.T) {
	c, _, mu, _ := idleHistoryFixture(t)
	mu.Lock()
	c.history.saved.Messages = make([]ConversationMessage, 100000)
	for i := range c.history.saved.Messages {
		c.history.saved.Messages[i] = ConversationMessage{Role: "agent", Text: "invented"}
	}
	mu.Unlock()
	// The history and backing array exist before allocation accounting begins.
	// No GC or release earns credit for this observation's allocation bound.
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	r := c.HistoryResidencyReport(time.Now())
	runtime.ReadMemStats(&after)
	if r.SavedRows != 100000 || r.Coverage.SampledRows > 4*historyResidencyRowSamples || !r.Coverage.Partial {
		t.Fatalf("unbounded or unlabelled sample: %+v", r.Coverage)
	}
	if delta := after.TotalAlloc - before.TotalAlloc; delta > 64<<10 {
		t.Fatalf("diagnostic allocated %d bytes", delta)
	}
	if r.EstimatedPayloadBytes < 100000*uint64(len("invented")) {
		t.Fatal("row estimate did not scale its sample")
	}
}

func TestHistoryResidencyInspectionDeadlineAndLimit(t *testing.T) {
	var registry Runtime
	for i := 0; i < 20; i++ {
		c := NewConversation(Identity{ID: strings.Repeat("x", i+1), Provider: "test"}, InitialActivity{}, false, false)
		registry.PutConversationLocked(c.ID(), c)
	}
	refs, total := registry.ConversationRefsLocked(3)
	if len(refs) != 3 || total != 20 {
		t.Fatalf("reference limit: %d/%d", len(refs), total)
	}
	began := time.Now()
	r := InspectHistoryResidency(refs, total, began, began.Add(-time.Millisecond))
	if r.State != "partial" || r.InspectedChats != 0 {
		t.Fatalf("deadline ignored: %+v", r)
	}
}

func TestHistoryResidencyReportsAWorkingLeaseWithoutChangingIt(t *testing.T) {
	c, _, _, _ := idleHistoryFixture(t)
	release, err := c.AcquireHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	c.SetReplaying(true)
	r := c.HistoryResidencyReport(time.Now())
	if r.ActiveLeases != 1 || !containsReason(r.HoldReasons, "leased") || !containsReason(r.HoldReasons, "replay_or_restore") {
		t.Fatalf("active reasons lost: %+v", r)
	}
	if c.residency.state.Load() != 1 {
		t.Fatal("diagnostics acquired or released a lease")
	}
}

func containsReason(reasons []string, want string) bool {
	for _, reason := range reasons {
		if reason == want {
			return true
		}
	}
	return false
}
