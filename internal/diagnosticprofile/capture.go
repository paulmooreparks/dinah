package diagnosticprofile

import (
	"context"
	"runtime"
	"time"

	"github.com/google/pprof/profile"
)

type Window struct {
	State         string `json:"state"`
	StartedUTC    string `json:"startedUtc"`
	EndedUTC      string `json:"endedUtc"`
	MutexFraction int    `json:"mutexFraction"`
	BlockRateNS   int    `json:"blockRateNs"`
	Delta         bool   `json:"delta"`
}

type captureBackend struct {
	mutex func(int) int
	block func(int)
	raw   func(context.Context, string) (*profile.Profile, string)
}

// Capture admits a bounded sampling window. Its owner goroutine always joins
// cleanup before returning, including when the caller cancels or disconnects.
func Capture(ctx context.Context, top, seconds int) Snapshot {
	return CaptureWithSampleIndex(ctx, top, seconds, "inuse")
}

// CaptureWithSampleIndex ranks the end heap by the requested cumulative metric.
// Mutex and block sections retain their sampling-window deltas.
func CaptureWithSampleIndex(ctx context.Context, top, seconds int, sampleIndex string) Snapshot {
	rank, ok := heapRank(sampleIndex)
	if !ok {
		return unavailableCapture("invalid_sample_index")
	}
	if seconds < 10 || seconds > 120 {
		return unavailableCapture("invalid_duration")
	}
	return captureWindow(ctx, top, time.Duration(seconds)*time.Second, captureBackend{runtime.SetMutexProfileFraction, runtime.SetBlockProfileRate, readRaw}, rank)
}

func unavailableCapture(reason string) Snapshot {
	s := Section{State: "unavailable", Reason: reason}
	return Snapshot{UTC: time.Now().UTC().Format(time.RFC3339Nano), Sampling: SamplingState(), Heap: s, Mutex: s, Block: s}
}

func captureWindow(ctx context.Context, top int, duration time.Duration, backend captureBackend, heapRankBy ...string) Snapshot {
	if !captureMu.TryLock() {
		out := unavailableCapture("capture_busy")
		out.Heap.State, out.Mutex.State, out.Block.State = "busy", "busy", "busy"
		return out
	}
	done := make(chan Snapshot, 1)
	go func() {
		out := unavailableCapture("capture_failed")
		restored := false
		old := SamplingState()
		oldMutex := 0
		defer func() {
			if restored {
				backend.block(old.BlockRateNS)
				backend.mutex(oldMutex)
				samplingMu.Lock()
				sampling = old
				samplingMu.Unlock()
			}
			if recover() != nil {
				out = unavailableCapture("capture_panicked")
			}
			captureMu.Unlock()
			done <- out
		}()
		oldMutex = backend.mutex(-1)
		// There is no runtime block-rate getter. This package exclusively owns
		// block sampling; it restores its tracked rate and never guesses a value.
		if old.State == "unavailable" || oldMutex != old.MutexFraction {
			out = unavailableCapture("sampling_owner_unavailable")
			return
		}
		start := time.Now().UTC()
		deadline := start.Add(duration)
		backend.mutex(100)
		restored = true
		backend.block(10000000)
		samplingMu.Lock()
		sampling = Sampling{State: "enabled", MutexFraction: 100, BlockRateNS: 10000000, Coverage: "Bounded capture; mutex and block values are end minus start."}
		samplingMu.Unlock()
		ownerCtx := context.Background()
		beforeMutex, mReason := backend.raw(ownerCtx, "mutex")
		beforeBlock, bReason := backend.raw(ownerCtx, "block")
		if mReason != "" || bReason != "" {
			out = unavailableCapture("baseline_unavailable_or_size_limit")
			return
		}
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		select {
		case <-ctx.Done():
			out = unavailableCapture("cancelled")
			return
		case <-timer.C:
		}
		backend.block(old.BlockRateNS)
		backend.mutex(oldMutex)
		samplingMu.Lock()
		sampling = old
		samplingMu.Unlock()
		restored = false
		afterMutex, mReason := backend.raw(ownerCtx, "mutex")
		afterBlock, bReason := backend.raw(ownerCtx, "block")
		end := time.Now().UTC()

		out = Snapshot{UTC: end.Format(time.RFC3339Nano), Sampling: old, Window: &Window{State: "completed", StartedUTC: start.Format(time.RFC3339Nano), EndedUTC: end.Format(time.RFC3339Nano), MutexFraction: 100, BlockRateNS: 10000000, Delta: true}}
		out.Mutex = profileDelta(ownerCtx, beforeMutex, afterMutex, mReason, top)
		out.Block = profileDelta(ownerCtx, beforeBlock, afterBlock, bReason, top)
		out.Heap = read(ownerCtx, "heap", top, heapRankBy...)
		out.Heap.TypeAttribution = "runtime_profiles_do_not_expose_live_types"
	}()
	return <-done
}

func profileDelta(ctx context.Context, start, end *profile.Profile, reason string, top int) Section {
	if reason != "" || start == nil || end == nil {
		return Section{State: "unavailable", Reason: "end_profile_unavailable_or_size_limit"}
	}
	start.Scale(-1)
	delta, err := profile.Merge([]*profile.Profile{end, start})
	if err != nil {
		return Section{State: "unavailable", Reason: "incompatible_profile_window"}
	}
	for _, s := range delta.Sample {
		for _, v := range s.Value {
			if v < 0 {
				return Section{State: "unavailable", Reason: "profile_counter_reset"}
			}
		}
	}
	return summarize(ctx, delta, top)
}
