// Package diagnosticprofile exposes bounded numeric summaries of Go profiles.
// It never returns sample labels, filenames, mappings or object contents.
package diagnosticprofile

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/pprof/profile"
)

const MaxProfileBytes = 8 << 20
const MaxResponseBytes = 2 << 20

var captureMu sync.Mutex
var samplingMu sync.Mutex
var sampling Sampling

type Sampling struct {
	State         string `json:"state"`
	MutexFraction int    `json:"mutexFraction"`
	BlockRateNS   int    `json:"blockRateNs"`
	SinceUTC      string `json:"sinceUtc,omitempty"`
	Coverage      string `json:"coverage"`
}

// ConfigureSampling is called only by the process startup owner. It is opt-in.
// All block-rate changes in the product must remain owned by this package.
func ConfigureSampling(enabled bool) {
	samplingMu.Lock()
	defer samplingMu.Unlock()
	if sampling.State != "" {
		return
	}
	sampling = Sampling{State: "disabled", Coverage: "No mutex or block samples were enabled by this owner."}
	if !enabled {
		return
	}
	if runtime.SetMutexProfileFraction(-1) != 0 {
		sampling.State = "unavailable"
		sampling.Coverage = "Another mutex sampling owner is active; its settings were preserved."
		return
	}
	runtime.SetMutexProfileFraction(100)
	runtime.SetBlockProfileRate(10000000)
	sampling = Sampling{State: "enabled", MutexFraction: 100, BlockRateNS: 10000000, SinceUTC: time.Now().UTC().Format(time.RFC3339Nano), Coverage: "Sampled since the startup owner enabled collection; earlier contention is unavailable."}
}
func SamplingState() Sampling {
	samplingMu.Lock()
	defer samplingMu.Unlock()
	if sampling.State == "" {
		return Sampling{State: "disabled", Coverage: "Sampling has not been enabled by the startup owner."}
	}
	return sampling
}

type Value struct {
	Name  string `json:"name"`
	Unit  string `json:"unit"`
	Value int64  `json:"value"`
}
type Frame struct {
	Function string `json:"function"`
	Line     int64  `json:"line"`
}
type Entry struct {
	Stack  []Frame `json:"stack"`
	Values []Value `json:"values"`
}
type Section struct {
	State           string  `json:"state"`
	Reason          string  `json:"reason,omitempty"`
	Sampled         bool    `json:"sampled"`
	DurationMS      float64 `json:"durationMs"`
	Totals          []Value `json:"totals,omitempty"`
	Top             []Entry `json:"top,omitempty"`
	Truncated       bool    `json:"truncated"`
	TypeAttribution string  `json:"typeAttribution,omitempty"`
}
type Snapshot struct {
	UTC      string   `json:"utc"`
	Sampling Sampling `json:"sampling"`
	Heap     Section  `json:"heap"`
	Mutex    Section  `json:"mutex"`
	Block    Section  `json:"block"`
	Window   *Window  `json:"window,omitempty"`
}
type writer struct {
	ctx context.Context
	b   bytes.Buffer
	max int
}

func (w *writer) Write(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if len(b) > w.max-w.b.Len() {
		return 0, errors.New("profile_size_limit")
	}
	return w.b.Write(b)
}

func Read(ctx context.Context, top int) Snapshot {
	return ReadWithSampleIndex(ctx, top, "inuse")
}

// ReadWithSampleIndex selects the heap ranking without changing its values or sampling.
func ReadWithSampleIndex(ctx context.Context, top int, sampleIndex string) Snapshot {
	rank, ok := heapRank(sampleIndex)
	if !ok {
		return unavailableCapture("invalid_sample_index")
	}
	out := Snapshot{UTC: time.Now().UTC().Format(time.RFC3339Nano), Sampling: SamplingState()}
	unavailable := Section{State: "busy", Reason: "Another profile snapshot is running."}
	if !captureMu.TryLock() {
		out.Heap = unavailable
		out.Mutex = unavailable
		out.Block = unavailable
		return out
	}
	defer captureMu.Unlock()
	if top < 1 {
		top = 10
	}
	if top > 20 {
		top = 20
	}
	out.Heap = read(ctx, "heap", top, rank)
	out.Heap.TypeAttribution = "runtime_profiles_do_not_expose_live_types"
	if out.Sampling.State != "enabled" {
		s := Section{State: "unavailable", Reason: "sampling_disabled_or_unowned"}
		out.Mutex = s
		out.Block = s
		return out
	}
	out.Mutex = read(ctx, "mutex", top)
	out.Block = read(ctx, "block", top)
	return out
}
func read(ctx context.Context, name string, top int, rankBy ...string) Section {
	began := time.Now()
	decoded, reason := readRaw(ctx, name)
	if reason != "" {
		return Section{State: "unavailable", Sampled: true, Reason: reason}
	}
	result := summarize(ctx, decoded, top, rankBy...)
	result.DurationMS = float64(time.Since(began)) / float64(time.Millisecond)
	return result
}
func readRaw(ctx context.Context, name string) (*profile.Profile, string) {
	if ctx.Err() != nil {
		return nil, "cancelled"
	}
	p := pprof.Lookup(name)
	if p == nil {
		return nil, "profile_unavailable"
	}
	w := writer{ctx: ctx, max: MaxProfileBytes}
	if err := p.WriteTo(&w, 0); err != nil {
		return nil, "capture_failed_or_size_limit"
	}
	gz, err := gzip.NewReader(bytes.NewReader(w.b.Bytes()))
	if err != nil {
		return nil, "invalid_runtime_profile"
	}
	plain, err := io.ReadAll(io.LimitReader(gz, MaxProfileBytes+1))
	gz.Close()
	if err != nil || len(plain) > MaxProfileBytes {
		return nil, "expanded_profile_size_limit"
	}
	decoded, err := profile.ParseData(plain)
	if err != nil {
		return nil, "invalid_runtime_profile"
	}
	if len(decoded.Sample) > 50000 {
		return nil, "profile_sample_limit"
	}
	return decoded, ""
}
func safeSymbol(name string) string {
	if len(name) > 256 || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00\r\n\t :") {
		return "unknown"
	}
	return name
}
func heapRank(sampleIndex string) (string, bool) {
	switch sampleIndex {
	case "", "inuse":
		return "inuse_space", true
	case "alloc":
		return "alloc_space", true
	default:
		return "", false
	}
}

func summarize(ctx context.Context, p *profile.Profile, top int, rankBy ...string) Section {
	result := Section{State: "measured", Sampled: true}
	if len(p.SampleType) == 0 || len(p.SampleType) > 8 {
		return Section{State: "unavailable", Reason: "too_many_sample_types"}
	}
	names := make([]Value, len(p.SampleType))
	rank := 0
	allowed := map[string]bool{"alloc_objects": true, "alloc_space": true, "inuse_objects": true, "inuse_space": true, "contentions": true, "delay": true, "samples": true, "cpu": true}
	for i, t := range p.SampleType {
		if !allowed[t.Type] || !(t.Unit == "count" || t.Unit == "bytes" || t.Unit == "nanoseconds") {
			return Section{State: "unavailable", Reason: "unsupported_sample_units"}
		}
		names[i] = Value{Name: t.Type, Unit: t.Unit}
		if t.Type == "inuse_space" || t.Type == "delay" {
			rank = i
		}
	}
	if len(rankBy) > 0 && rankBy[0] != "" {
		found := false
		for i, t := range p.SampleType {
			if t.Type == rankBy[0] {
				rank, found = i, true
				break
			}
		}
		if !found {
			return Section{State: "unavailable", Reason: "sample_index_unavailable"}
		}
	}
	result.Totals = append([]Value(nil), names...)
	entries := map[string]*Entry{}
	for si, s := range p.Sample {
		if si >= 50000 {
			result.State = "partial"
			result.Truncated = true
			break
		}
		if ctx.Err() != nil {
			result.State = "partial"
			result.Reason = "cancelled"
			result.Truncated = true
			break
		}
		if len(s.Value) != len(names) {
			return Section{State: "unavailable", Reason: "invalid_sample_values"}
		}
		frames := []Frame{}
		var key strings.Builder
		for _, loc := range s.Location {
			for _, line := range loc.Line {
				if line.Function == nil {
					continue
				}
				f := Frame{Function: safeSymbol(line.Function.Name), Line: line.Line}
				frames = append(frames, f)
				fmt.Fprintf(&key, "%s:%d;", f.Function, f.Line)
				if len(frames) >= 24 {
					break
				}
			}
			if len(frames) >= 24 {
				break
			}
		}
		if len(frames) == 0 {
			frames = append(frames, Frame{Function: "unknown"})
		}
		k := key.String()
		e := entries[k]
		if e == nil {
			e = &Entry{Stack: frames, Values: append([]Value(nil), names...)}
			entries[k] = e
		}
		for i, v := range s.Value {
			e.Values[i].Value += v
			result.Totals[i].Value += v
		}
	}
	for _, e := range entries {
		result.Top = append(result.Top, *e)
	}
	sort.Slice(result.Top, func(i, j int) bool { return result.Top[i].Values[rank].Value > result.Top[j].Values[rank].Value })
	if len(result.Top) > top {
		result.Top = result.Top[:top]
		result.Truncated = true
	}
	return result
}

var _ io.Writer = (*writer)(nil)
