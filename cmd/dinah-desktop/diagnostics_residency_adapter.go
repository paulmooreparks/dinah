package main

import (
	"math"
	"time"

	"studio/internal/sessionhost"
)

func (a *App) diagnosticResidencyReport(now time.Time, maxChats int) DiagnosticResidencySnapshot {
	r := a.historyResidencyReport(maxChats)
	out := DiagnosticResidencySnapshot{State: r.State, UTC: now.UTC().Format(time.RFC3339Nano), Truncated: r.TotalChats < 0 || r.InspectedChats < r.TotalChats, Records: make([]DiagnosticResidencyRow, 0, len(r.Chats))}
	for _, row := range r.Chats {
		out.Records = append(out.Records, diagnosticResidencyRow(row))
	}
	return out
}

func diagnosticResidencyRow(r sessionhost.HistoryResidencyRecord) DiagnosticResidencyRow {
	provider := r.Provider
	switch provider {
	case "devin", "codex", "claude", "ollama", "copilot", "unknown", "":
	default:
		provider = "unknown"
	}
	bytes := func(n uint64) int64 {
		if n > math.MaxInt64 {
			return math.MaxInt64
		}
		return int64(n)
	}
	leases := min(max(r.ActiveLeases, 0), int64(int(^uint(0)>>1)))
	return DiagnosticResidencyRow{
		ID: r.ID, Provider: provider, State: r.State, SavedRows: r.SavedRows, ReplayRows: r.ReplayRows,
		EstimatedPayloadBytes: bytes(r.EstimatedPayloadBytes), EstimatedContainerBytes: bytes(r.EstimatedContainerBytes),
		EstimationMethod: r.EstimationMethod, ActiveLeases: int(leases), HoldReasons: append([]string{}, r.HoldReasons...),
		Coverage: DiagnosticResidencyCoverage{RowCountsKnown: r.Coverage.RowCountsKnown, SampledRows: r.Coverage.SampledRows,
			TotalRows: r.Coverage.TotalRows, SampledParts: r.Coverage.SampledParts, Partial: r.Coverage.Partial,
			LocalHoldChecksOnly: true, OmittedComponents: append([]string{}, r.Coverage.OmittedComponents...)},
	}
}
