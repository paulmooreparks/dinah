package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestNativeFiveWorkerLatency measures real Send-to-turn-end latency with an
// invented provider, twenty open chats and five simultaneous working chats.
func TestNativeFiveWorkerLatency(t *testing.T) {
	a, conn := providerTestApp(t)
	workspace := t.TempDir()
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = fmt.Sprintf("codex:latency-%02d", i)
		s := newSessionState(&sessionSeed{ID: ids[i], Provider: "codex", Cwd: workspace}, sessionInitial{Open: true})
		a.runtime.PutConversationLocked(ids[i], s)
		a.transcriptCapture().Initialize(s, false)
		testAppletBridge(t, a, workspace, s.ID())
	}
	type ended struct {
		id  string
		at  time.Time
		err string
	}
	events := make(chan ended, 64)
	a.sink = func(name string, data any) {
		if name == "agent:turn" {
			m := data.(map[string]any)
			id, _ := m["sessionId"].(string)
			err, _ := m["error"].(string)
			events <- ended{id, time.Now(), err}
		}
	}
	starts := map[string]time.Time{}
	var mu sync.Mutex
	latencies := []float64{}
	for round := 0; round < 6; round++ {
		gate := make(chan struct{})
		sent := make(chan error, 5)
		for _, id := range ids[:5] {
			go func(id string) {
				<-gate
				mu.Lock()
				starts[id] = time.Now()
				mu.Unlock()
				sent <- a.Send(id, "Invented measured prompt", nil, nil)
			}(id)
		}
		close(gate)
		for i := 0; i < 5; i++ {
			if err := <-sent; err != nil {
				t.Fatal(err)
			}
		}
		for i := 0; i < 5; i++ {
			select {
			case end := <-events:
				if end.err != "" {
					t.Fatal(end.err)
				}
				mu.Lock()
				began := starts[end.id]
				mu.Unlock()
				if began.IsZero() {
					t.Fatal("unexpected turn identity")
				}
				if round > 0 {
					latencies = append(latencies, float64(end.at.Sub(began))/float64(time.Millisecond))
				}
			case <-time.After(30 * time.Second):
				t.Fatal("five-worker turn did not settle")
			}
		}
		if round == 0 {
			// Keep the same modest settings shape on both source versions. Startup
			// registration and the first native marker are excluded from measurement.
			if err := a.updateSettings(func(s *Settings) error {
				if s.SessionTitles == nil {
					s.SessionTitles = map[string]string{}
				}
				for _, id := range ids {
					s.SessionTitles[id] = "Invented title"
				}
				data, err := json.MarshalIndent(s, "", "  ")
				if err != nil {
					return err
				}
				extra := ((15 << 10) - len(data)) / len(ids)
				if extra < 0 {
					return fmt.Errorf("invented settings already exceed small fixture budget")
				}
				for _, id := range ids {
					s.SessionTitles[id] += strings.Repeat("x", extra)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(configDir(), "settings.json"))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("settingsBytes=%d open=20 workers=5 measuredRounds=5 warmupRounds=1", len(data))
		}
	}
	if !a.turnIO().Close(testWait) {
		t.Fatal("five workers did not join")
	}
	prompts := 0
	for _, call := range conn.calls.Snapshot() {
		if call.method == "session/prompt" {
			prompts++
		}
	}
	if prompts != 30 {
		t.Fatalf("provider prompts=%d want 30", prompts)
	}
	sort.Float64s(latencies)
	sum := 0.0
	for _, v := range latencies {
		sum += v
	}
	report := struct {
		Count          int `json:"count"`
		Mean, P95, Max float64
		Samples        []float64
	}{len(latencies), sum / float64(len(latencies)), latencies[23], latencies[24], latencies}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sendToTurnEndMS=%s", data)
}
