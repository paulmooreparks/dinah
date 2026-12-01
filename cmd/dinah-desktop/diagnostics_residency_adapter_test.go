package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"studio/internal/applet"
	"studio/internal/providers"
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

func TestDiagnosticResidencyAdapterRegisteredProviders(t *testing.T) {
	schema, err := diagnosticsSources.ReadFile("diagnostics-profile.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(schema, &root); err != nil {
		t.Fatal(err)
	}
	properties := root["properties"].(map[string]any)
	residency := properties["residency"].(map[string]any)["properties"].(map[string]any)
	records := residency["records"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	providerSchema, err := json.Marshal(records["provider"])
	if err != nil {
		t.Fatal(err)
	}
	for id := range providers.Registry {
		t.Run(id, func(t *testing.T) {
			row := diagnosticResidencyRow(sessionhost.HistoryResidencyRecord{Provider: id})
			if row.Provider != id {
				t.Fatalf("registered provider became %q", row.Provider)
			}
			encoded, err := json.Marshal(row.Provider)
			if err != nil {
				t.Fatal(err)
			}
			if err := applet.Validate(providerSchema, string(encoded)); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, id := range []string{"unknown", "future-provider_42"} {
		encoded, _ := json.Marshal(id)
		if err := applet.Validate(providerSchema, string(encoded)); err != nil {
			t.Fatal(err)
		}
	}
}
