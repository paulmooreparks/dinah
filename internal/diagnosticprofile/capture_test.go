package diagnosticprofile

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/pprof/profile"
)

func contentionProfile(value int64) *profile.Profile {
	f := &profile.Function{ID: 1, Name: "fixture.contention", Filename: "PRIVATE"}
	l := &profile.Location{ID: 1, Line: []profile.Line{{Function: f, Line: 7}}}
	return &profile.Profile{PeriodType: &profile.ValueType{Type: "contentions", Unit: "count"}, Period: 1, SampleType: []*profile.ValueType{{Type: "contentions", Unit: "count"}}, Function: []*profile.Function{f}, Location: []*profile.Location{l}, Sample: []*profile.Sample{{Location: []*profile.Location{l}, Value: []int64{value}, Label: map[string][]string{"secret": {"PRIVATE"}}}}}
}

func TestCaptureRestoresNormalCancelDeadlineAndPanic(t *testing.T) {
	for _, mode := range []string{"normal", "cancel", "deadline", "panic"} {
		t.Run(mode, func(t *testing.T) {
			old := sampling
			sampling = Sampling{State: "disabled", MutexFraction: 7, BlockRateNS: 13}
			defer func() { sampling = old }()
			mutexRate, blockRate := 7, 13
			entered := make(chan struct{})
			var once sync.Once
			backend := captureBackend{
				mutex: func(v int) int {
					old := mutexRate
					if v >= 0 {
						mutexRate = v
					}
					return old
				},
				block: func(v int) { blockRate = v },
				raw: func(context.Context, string) (*profile.Profile, string) {
					once.Do(func() { close(entered) })
					if mode == "panic" {
						panic("private panic")
					}
					return contentionProfile(1), ""
				},
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "deadline" {
				ctx, cancel = context.WithTimeout(context.Background(), time.Millisecond)
				defer cancel()
			}
			if mode == "cancel" {
				go func() { <-entered; cancel() }()
			}
			got := captureWindow(ctx, 1, 3*time.Millisecond, backend)
			if mutexRate != 7 || blockRate != 13 || SamplingState().MutexFraction != 7 {
				t.Fatalf("rates not restored: %d %d %+v", mutexRate, blockRate, SamplingState())
			}
			if mode == "normal" && (got.Window == nil || !got.Window.Delta) {
				t.Fatalf("missing window: %+v", got)
			}
			if mode == "panic" && got.Heap.Reason != "capture_panicked" {
				t.Fatalf("panic not contained: %+v", got)
			}
		})
	}
}

func TestCaptureBusyAndWindowDeltaExcludesEarlierContention(t *testing.T) {
	old := sampling
	sampling = Sampling{State: "disabled"}
	defer func() { sampling = old }()
	var mu sync.Mutex
	rate := 0
	reached := make(chan struct{})
	calls := 0
	backend := captureBackend{
		mutex: func(v int) int {
			mu.Lock()
			defer mu.Unlock()
			old := rate
			if v >= 0 {
				rate = v
			}
			return old
		},
		block: func(int) {},
		raw: func(context.Context, string) (*profile.Profile, string) {
			calls++
			if calls == 2 {
				close(reached)
			}
			if calls <= 2 {
				return contentionProfile(100), ""
			}
			return contentionProfile(107), ""
		},
	}
	result := make(chan Snapshot, 1)
	go func() { result <- captureWindow(context.Background(), 1, 20*time.Millisecond, backend) }()
	<-reached
	busy := captureWindow(context.Background(), 1, time.Millisecond, backend)
	if busy.Mutex.State != "busy" {
		t.Fatalf("concurrent capture admitted: %+v", busy)
	}
	got := <-result
	for _, s := range []Section{got.Mutex, got.Block} {
		if len(s.Totals) != 1 || s.Totals[0].Value != 7 {
			t.Fatalf("earlier contention included: %+v", s)
		}
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "PRIVATE") {
		t.Fatal("profile metadata leaked")
	}
}

func TestCaptureRejectsInvalidDuration(t *testing.T) {
	for _, seconds := range []int{-1, 0, 9, 121} {
		if got := Capture(context.Background(), 1, seconds); got.Heap.Reason != "invalid_duration" {
			t.Fatal(got)
		}
	}
}
