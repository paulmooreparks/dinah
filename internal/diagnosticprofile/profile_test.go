package diagnosticprofile

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"github.com/google/pprof/profile"
)

func TestSummaryDropsPrivateProfileFields(t *testing.T) {
	p := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "inuse_space", Unit: "bytes"}},
		Sample:     []*profile.Sample{{Value: []int64{42}, Label: map[string][]string{"chat": {"PRIVATE CHAT CONTENT"}}, Location: []*profile.Location{{Mapping: &profile.Mapping{File: "C:/PRIVATE/file.exe"}, Line: []profile.Line{{Function: &profile.Function{Name: "runtime.fixture", Filename: "C:/PRIVATE/source.go"}, Line: 12}}}}}},
		Comments:   []string{"PRIVATE COMMENT"},
	}
	got := summarize(context.Background(), p, 10)
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "Filename") {
		t.Fatal(string(raw))
	}
	if got.Totals[0].Value != 42 || got.Top[0].Stack[0].Function != "runtime.fixture" {
		t.Fatal(string(raw))
	}
}

func TestSummaryCancellationAndBounds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := &profile.Profile{SampleType: []*profile.ValueType{{Type: "inuse_space", Unit: "bytes"}}, Sample: []*profile.Sample{{Value: []int64{1}}}}
	got := summarize(ctx, p, 1)
	if got.State != "partial" || !got.Truncated {
		t.Fatalf("%+v", got)
	}
	w := writer{ctx: context.Background(), max: 3}
	if _, err := w.Write([]byte("1234")); err == nil || w.b.Len() != 0 {
		t.Fatal("size limit failed")
	}
	w.ctx = ctx
	if _, err := w.Write([]byte("1")); err == nil {
		t.Fatal("cancelled write succeeded")
	}
}

func TestConcurrentCaptureReturnsBusy(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	got := Read(context.Background(), 10)
	if got.Heap.State != "busy" || got.Mutex.State != "busy" || got.Block.State != "busy" {
		t.Fatalf("%+v", got)
	}
}

func TestReadHeapWithoutChangingSampling(t *testing.T) {
	before := SamplingState()
	got := Read(context.Background(), 2)
	if got.Heap.State != "measured" {
		t.Fatalf("%+v", got.Heap)
	}
	if len(got.Heap.Top) > 2 || got.Heap.TypeAttribution == "" {
		t.Fatalf("%+v", got.Heap)
	}
	if SamplingState() != before {
		t.Fatal("read changed sampling")
	}
}

func TestSamplingPreservesForeignOwner(t *testing.T) {
	old := runtime.SetMutexProfileFraction(7)
	before := sampling
	defer func() { runtime.SetMutexProfileFraction(old); sampling = before }()
	sampling = Sampling{}
	ConfigureSampling(true)
	if got := SamplingState(); got.State != "unavailable" || runtime.SetMutexProfileFraction(-1) != 7 {
		t.Fatalf("foreign owner changed: %+v", got)
	}
}

func TestSamplingRequiresOptIn(t *testing.T) {
	before := sampling
	old := runtime.SetMutexProfileFraction(-1)
	defer func() { sampling = before }()
	sampling = Sampling{}
	ConfigureSampling(false)
	if got := SamplingState(); got.State != "disabled" || runtime.SetMutexProfileFraction(-1) != old {
		t.Fatalf("disabled collection changed sampling: %+v", got)
	}
}

func TestHeapSampleIndexChangesRanking(t *testing.T) {
	p := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "alloc_space", Unit: "bytes"}, {Type: "inuse_space", Unit: "bytes"}},
		Sample: []*profile.Sample{
			{Value: []int64{1000, 1}, Location: []*profile.Location{{Line: []profile.Line{{Function: &profile.Function{Name: "fixture.alloc"}}}}}},
			{Value: []int64{10, 100}, Location: []*profile.Location{{Line: []profile.Line{{Function: &profile.Function{Name: "fixture.live"}}}}}},
		},
	}
	for _, tc := range []struct{ input, want string }{{"", "fixture.live"}, {"inuse", "fixture.live"}, {"alloc", "fixture.alloc"}} {
		rank, ok := heapRank(tc.input)
		if !ok {
			t.Fatal(tc.input)
		}
		got := summarize(context.Background(), p, 1, rank)
		if got.State != "measured" || len(got.Top) != 1 || got.Top[0].Stack[0].Function != tc.want || !got.Truncated {
			t.Fatalf("%q: %+v", tc.input, got)
		}
		if got.Totals[0].Value != 1010 || got.Totals[1].Value != 101 {
			t.Fatalf("ranking changed totals: %+v", got.Totals)
		}
	}
	if got := summarize(context.Background(), p, 1, "missing"); got.Reason != "sample_index_unavailable" {
		t.Fatal(got)
	}
	if got := ReadWithSampleIndex(context.Background(), 1, "invalid"); got.Heap.Reason != "invalid_sample_index" {
		t.Fatal(got)
	}
	if got := CaptureWithSampleIndex(context.Background(), 1, 10, "invalid"); got.Heap.Reason != "invalid_sample_index" {
		t.Fatal(got)
	}
}
