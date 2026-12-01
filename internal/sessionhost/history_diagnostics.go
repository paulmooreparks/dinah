package sessionhost

import (
	"time"
	"unsafe"

	"studio/internal/acp"
)

const HistoryResidencyMaxChats = 256
const HistoryResidencyInspectionBudget = 20 * time.Millisecond
const historyResidencyRowSamples = 32
const historyResidencyPartSamples = 128

// HistoryResidencyCoverage describes the observations behind byte estimates.
// Estimates count logical references, not unique physical heap allocations.
type HistoryResidencyCoverage struct {
	RowCountsKnown    bool     `json:"rowCountsKnown"`
	TotalRows         int      `json:"totalRows"`
	SampledRows       int      `json:"sampledRows"`
	SampledParts      int      `json:"sampledParts"`
	Partial           bool     `json:"partial"`
	HoldChecks        string   `json:"holdChecks"`
	OmittedComponents []string `json:"omittedComponents"`
}

type HistoryResidencyRecord struct {
	ID                      string                   `json:"id"`
	Provider                string                   `json:"provider"`
	State                   string                   `json:"state"`
	SavedRows               int                      `json:"savedRows"`
	ReplayRows              int                      `json:"replayRows"`
	EstimatedPayloadBytes   uint64                   `json:"estimatedPayloadBytes"`
	EstimatedContainerBytes uint64                   `json:"estimatedContainerBytes"`
	EstimationMethod        string                   `json:"estimationMethod"`
	Coverage                HistoryResidencyCoverage `json:"coverage"`
	ActiveLeases            int64                    `json:"activeLeases"`
	HoldReasons             []string                 `json:"holdReasons"`
}

type HistoryResidencySnapshot struct {
	State          string                   `json:"state"`
	Chats          []HistoryResidencyRecord `json:"chats"`
	TotalChats     int                      `json:"totalChats"`
	InspectedChats int                      `json:"inspectedChats"`
	ElapsedNS      int64                    `json:"elapsedNs"`
	BudgetNS       int64                    `json:"budgetNs"`
}

// HistoryResidencyReport observes memory without loading, evicting or updating
// access times. Locks follow gate, transcript, conversation order and never wait.
func (c *Conversation) HistoryResidencyReport(now time.Time) HistoryResidencyRecord {
	return c.historyResidencyReport(now, time.Now().Add(HistoryResidencyInspectionBudget))
}

func (c *Conversation) historyResidencyReport(now, deadline time.Time) HistoryResidencyRecord {
	out := HistoryResidencyRecord{ID: c.ID(), Provider: c.Provider(), State: "busy", EstimationMethod: "unavailable", HoldReasons: []string{}, Coverage: HistoryResidencyCoverage{Partial: true, HoldChecks: "not_inspected"}}
	r := &c.residency
	out.ActiveLeases = max(r.state.Load(), 0)
	if !r.gate.TryLock() {
		out.HoldReasons = append(out.HoldReasons, "reload_or_replacement")
		return out
	}
	defer r.gate.Unlock()
	if r.mu == nil {
		out.State = "unknown"
		out.HoldReasons = append(out.HoldReasons, "unmanaged")
		return out
	}
	if !r.mu.TryLock() {
		out.HoldReasons = append(out.HoldReasons, "transcript_busy")
		return out
	}
	defer r.mu.Unlock()
	if !c.mu.TryLock() {
		out.HoldReasons = append(out.HoldReasons, "conversation_busy")
		return out
	}
	defer c.mu.Unlock()
	out.State = "loaded"
	if r.unloaded {
		out.State = "unloaded"
	}
	out.ActiveLeases = max(r.state.Load(), 0)
	out.Coverage = HistoryResidencyCoverage{RowCountsKnown: !r.unloaded, HoldChecks: "local_state_only", OmittedComponents: []string{"allocator_overhead", "map_buckets", "shared_backing_deduplication", "external_holds", "answer_origin"}}
	out.EstimationMethod = "stratified_rows_logical_bytes_v1"
	add := func(condition bool, reason string) {
		if condition {
			out.HoldReasons = append(out.HoldReasons, reason)
		}
	}
	a, d, t, h := c.activity, c.details, c.turns, &c.history
	add(out.ActiveLeases > 0, "leased")
	add(a.WorkingLocked(), "turn_or_configuration")
	add(a.switching || a.ending != nil, "switch_or_shutdown")
	add(len(a.queued) != 0 || a.steer != nil || len(a.carrying) != 0 || t.CapturingLocked() || t.ReservedLocked() || t.PendingCountLocked() != 0, "pending_prompt_or_steer")
	add(d.RestoringLocked() || d.ReplayingLocked() || d.replayHolding || len(d.replayHeld) != 0 || len(d.replayed) != 0, "replay_or_restore")
	add(d.BackgroundCountLocked() != 0 || d.runtimeInterests != 0, "background_work")
	if d.hookSubagents != nil {
		add(*d.hookSubagents > 0, "background_work")
	} else if len(d.subagents) != 0 {
		add(true, "subagent_state_not_inspected")
	}
	add(h.replay != nil, "replay_capture")
	add(h.err != nil, "capture_error")
	add(h.dirty || h.saved != nil && !h.saved.Complete, "uncommitted_capture")
	add(h.saved != nil && h.saved.Deleted, "deleted")
	add(!r.unloaded && h.saved == nil, "no_saved_capture")
	add(!r.unloaded && now.Sub(idleHistoryClock)-time.Duration(r.lastAccess.Load()) < IdleHistoryAfter, "recent_access")
	add(len(h.genericTools) != 0, "open_tool_call")
	// Permission and invocation checks live outside this owner and may require
	// blocking or IO. Absence of a local reason is not a release recommendation.
	add(!r.unloaded, "external_holds_not_inspected")
	b := residencyEstimate{deadline: deadline, remaining: historyResidencyPartSamples, coverage: &out.Coverage}
	if h.saved != nil {
		out.SavedRows = len(h.saved.Messages)
		b.transcript(h.saved)
	}
	if h.replay != nil {
		out.ReplayRows = len(h.replay.Messages)
		if h.replay != h.saved {
			b.transcript(h.replay)
		}
	}
	for _, rows := range h.tools {
		if !b.part() {
			break
		}
		add(len(rows) != 0, "open_tool_call")
		b.container += uint64(len(rows)) * uint64(unsafe.Sizeof("")+unsafe.Sizeof((*toolRow)(nil)))
		for id, row := range rows {
			if !b.part() {
				break
			}
			if row == nil {
				b.coverage.Partial = true
				continue
			}
			b.payload += uint64(len(id) + len(row.title) + len(row.status))
			b.container += uint64(unsafe.Sizeof(toolRow{})) + uint64(cap(row.content))*uint64(unsafe.Sizeof(""))
			for _, text := range row.content {
				if !b.part() {
					break
				}
				b.payload += uint64(len(text))
			}
		}
		if !b.available() {
			break
		}
	}
	b.container += uint64(len(h.genericTools)) * uint64(unsafe.Sizeof("")+unsafe.Sizeof(historyPendingTool{}))
	b.container += uint64(len(h.retiredTools)) * uint64(unsafe.Sizeof("")+unsafe.Sizeof(historyToolPosition{}))
	for id := range h.genericTools {
		if !b.part() {
			break
		}
		b.payload += uint64(len(id))
	}
	for id := range h.retiredTools {
		if !b.part() {
			break
		}
		b.payload += uint64(len(id))
	}
	for _, rows := range h.messages {
		if !b.part() {
			break
		}
		b.container += uint64(len(rows)) * uint64(unsafe.Sizeof(messageKey{})+unsafe.Sizeof((*messageRow)(nil)))
		for key, row := range rows {
			if !b.part() {
				break
			}
			if row == nil {
				b.coverage.Partial = true
				continue
			}
			b.payload += uint64(len(key.turn) + len(key.item) + len(row.raw))
			b.container += uint64(unsafe.Sizeof(messageRow{}))
		}
		if !b.available() {
			break
		}
	}
	add(b.legacyLayout, "legacy_or_unsupported_tool_layout")
	add(out.Coverage.SampledRows < out.Coverage.TotalRows && !r.unloaded, "tool_layout_check_incomplete")
	out.EstimatedPayloadBytes, out.EstimatedContainerBytes = b.payload, b.container
	return out
}

type residencyEstimate struct {
	deadline           time.Time
	remaining          int
	coverage           *HistoryResidencyCoverage
	payload, container uint64
	legacyLayout       bool
}

func (b *residencyEstimate) available() bool {
	if b.remaining <= 0 || !time.Now().Before(b.deadline) {
		b.coverage.Partial = true
		return false
	}
	return true
}

func (b *residencyEstimate) part() bool {
	if !b.available() {
		return false
	}
	b.remaining--
	b.coverage.SampledParts++
	return true
}

func (b *residencyEstimate) transcript(tr *Transcript) {
	b.container += uint64(unsafe.Sizeof(Transcript{}))
	b.payload += uint64(len(tr.SessionID) + len(tr.Provider) + len(tr.Workspace) + len(tr.ParentSessionID) + len(tr.ParentWorkspace) + len(tr.Handoff) + len(tr.Summary) + len(tr.CaptureError))
	b.rows(tr.Messages)
	b.rows(tr.ParentHistory)
	b.container += uint64(cap(tr.StartedQueueIDs)) * uint64(unsafe.Sizeof(""))
	for _, id := range tr.StartedQueueIDs {
		if !b.part() {
			break
		}
		b.payload += uint64(len(id))
	}
}

func (b *residencyEstimate) rows(rows []ConversationMessage) {
	b.coverage.TotalRows += len(rows)
	b.container += uint64(cap(rows)) * uint64(unsafe.Sizeof(ConversationMessage{}))
	want := min(len(rows), historyResidencyRowSamples)
	var payload uint64
	var container uint64
	count := 0
	for i := 0; i < want; i++ {
		if !b.available() {
			break
		}
		// Evenly spaced positions include the tail without reading intervening rows.
		index := 0
		if want > 1 {
			index = i * (len(rows) - 1) / (want - 1)
		}
		m := &rows[index]
		if m.Role == "tool" && !validToolLayout(*m) {
			b.legacyLayout = true
		}
		payload += uint64(len(m.TurnID) + len(m.ItemID) + len(m.Role) + len(m.Text) + len(m.Provider) + len(m.SessionID) + len(m.Kind))
		if m.ToolLayout != nil {
			container += uint64(unsafe.Sizeof(ToolLayout{}))
		}
		if m.Delivered != nil {
			d := m.Delivered
			container += uint64(unsafe.Sizeof(DeliveredMessage{}))
			payload += uint64(len(d.Kind) + len(d.From) + len(d.FromSession) + len(d.Workspace) + len(d.Time) + len(d.Status) + len(d.Room) + len(d.RoomTitle) + len(d.Prompt))
		}
		container += uint64(cap(m.Images)) * uint64(unsafe.Sizeof(acp.ContentBlock{}))
		for j := range m.Images {
			if !b.part() {
				break
			}
			image := &m.Images[j]
			payload += uint64(len(image.Type) + len(image.Text) + len(image.Data) + len(image.MimeType) + len(image.URI) + len(image.Name) + len(image.Title))
			if image.Resource != nil {
				r := image.Resource
				container += uint64(unsafe.Sizeof(acp.EmbeddedResource{}))
				payload += uint64(len(r.URI) + len(r.MimeType) + len(r.Text) + len(r.Blob))
			}
		}
		b.coverage.SampledRows++
		count++
	}
	if count != len(rows) {
		b.coverage.Partial = true
	}
	if count != 0 {
		b.payload += payload * uint64(len(rows)) / uint64(count)
		b.container += container * uint64(len(rows)) / uint64(count)
	}
}

// InspectHistoryResidency shares one cooperative inspection deadline across
// records. Runtime scheduling can exceed that wall time, but work remains bounded.
func InspectHistoryResidency(chats []*Conversation, total int, began, deadline time.Time) HistoryResidencySnapshot {
	out := HistoryResidencySnapshot{State: "measured", Chats: make([]HistoryResidencyRecord, 0, min(len(chats), HistoryResidencyMaxChats)), TotalChats: total, BudgetNS: deadline.Sub(began).Nanoseconds()}
	for _, c := range chats {
		if len(out.Chats) >= HistoryResidencyMaxChats || !time.Now().Before(deadline) {
			break
		}
		if c == nil {
			continue
		}
		r := c.historyResidencyReport(began, deadline)
		out.Chats = append(out.Chats, r)
		if r.State == "busy" || r.State == "unknown" || r.Coverage.Partial {
			out.State = "partial"
		}
	}
	out.InspectedChats = len(out.Chats)
	if out.InspectedChats != total {
		out.State = "partial"
	}
	out.ElapsedNS = time.Since(began).Nanoseconds()
	return out
}
