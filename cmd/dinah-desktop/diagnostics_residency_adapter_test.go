package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"studio/internal/sessionhost"
)

func TestDiagnosticResidencyAdapterPreservesPartialAndSaturates(t *testing.T) {
	r := diagnosticResidencyRow(sessionhost.HistoryResidencyRecord{Provider: "private-provider-name", State: "busy", EstimationMethod: "unavailable",
		EstimatedPayloadBytes: math.MaxUint64, EstimatedContainerBytes: math.MaxUint64,
		Coverage: sessionhost.HistoryResidencyCoverage{Partial: true, HoldChecks: "not_inspected"}})
	if r.Provider != "unknown" || r.EstimatedPayloadBytes != math.MaxInt64 || r.EstimatedContainerBytes != math.MaxInt64 ||
		r.Coverage.RowCountsKnown || !r.Coverage.Partial || !r.Coverage.LocalHoldChecksOnly || r.HoldReasons == nil || r.Coverage.OmittedComponents == nil {
		t.Fatalf("invalid adapter result: %+v", r)
	}
	b, err := json.Marshal(r)
	if err != nil || strings.Contains(string(b), "null") || strings.Contains(string(b), "private-provider-name") {
		t.Fatalf("invalid wire result: %s, %v", b, err)
	}
}

func TestDiagnosticResidencyAdapterBusyRegistry(t *testing.T) {
	a := &App{}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	r := a.diagnosticResidencyReport(now, 256)
	if r.State != "busy" || !r.Truncated || r.Records == nil || r.UTC != now.Format(time.RFC3339Nano) {
		t.Fatalf("invalid busy snapshot: %+v", r)
	}
}
