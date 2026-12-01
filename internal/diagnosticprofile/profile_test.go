package diagnosticprofile

import (
	"context"
	"encoding/json"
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
