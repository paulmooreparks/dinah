package sessionhost

import (
	"fmt"
	"strings"
)

// A retired call retains its identity and row positions, never payload text.
type historyToolPosition struct{ index, last int }
type historyPendingTool struct {
	historyToolPosition
	finished bool
}

func (h *History) retireFinishedTools() {
	for id, call := range h.genericTools {
		if call.finished {
			if h.retiredTools == nil {
				h.retiredTools = make(map[string]historyToolPosition)
			}
			h.retiredTools[strings.Clone(id)] = call.historyToolPosition
			delete(h.genericTools, id)
		}
	}
	for tr, rows := range h.tools {
		if tr != h.saved {
			continue
		}
		for id, row := range rows {
			if !row.finished && !terminalToolStatus(row.status) {
				continue
			}
			if h.retiredTools == nil {
				h.retiredTools = make(map[string]historyToolPosition)
			}
			h.retiredTools[strings.Clone(id)] = historyToolPosition{row.index, row.last}
			delete(rows, id)
		}
		if len(rows) == 0 {
			delete(h.tools, tr)
		}
	}
}

func (h *History) observeGenericTool(callID string, isCall bool, status string) {
	if callID == "" || h.saved == nil {
		return
	}
	if _, retired := h.retiredTools[callID]; retired {
		h.lateToolUpdates++
		if !isCall {
			return
		}
		delete(h.retiredTools, callID)
	}
	if h.genericTools == nil {
		h.genericTools = make(map[string]historyPendingTool)
	}
	p, exists := h.genericTools[callID]
	if !exists || isCall {
		p.index = max(0, len(h.saved.Messages)-1)
	}
	p.last = max(0, len(h.saved.Messages)-1)
	if status != "" {
		p.finished = terminalToolStatus(status)
	}
	h.genericTools[strings.Clone(callID)] = p
}

func layoutForTool(r *toolRow, text string, fullBytes int) *ToolLayout {
	// This describes the rendered header. Snapshot capture already redacts its
	// title before constructing the row. If a cut removes part of the header,
	// the projection preserves only the displayed bytes.
	end := len(text)
	omitted := 0
	if fullBytes > maxConversationToolText {
		// Both capture writers append this notice themselves. Locate their
		// final appended notice, without interpreting arbitrary loaded text.
		if notice := strings.LastIndex(text, "\n["); notice >= 0 {
			end = notice
		} else {
			end = min(maxConversationToolText, end)
		}
		omitted = fullBytes - end
	}
	l := &ToolLayout{Version: 1, BodyEnd: end, OmittedBytes: omitted, ContentParts: r.contentParts, HasContent: r.content != nil}
	if r.title != "" && strings.HasPrefix(text, r.title) {
		l.TitleEnd = min(len(r.title), end)
	}
	l.StatusStart, l.StatusEnd = l.TitleEnd, l.TitleEnd
	cursor := l.TitleEnd
	if r.status != "" {
		if cursor != 0 {
			cursor++
		}
		prefix := "Status: " + r.status
		if cursor <= end && strings.HasPrefix(text[cursor:end], prefix) {
			l.StatusStart, l.StatusEnd = cursor, cursor+len(prefix)
			cursor = l.StatusEnd
		}
	}
	if l.HasContent && cursor > 0 && cursor < end {
		cursor++
	}
	l.BodyStart = min(cursor, end)
	return l
}

func validToolLayout(m ConversationMessage) bool {
	l := m.ToolLayout
	return l != nil && l.Version == 1 && l.TitleEnd >= 0 && l.TitleEnd <= l.BodyStart &&
		l.StatusStart >= l.TitleEnd && l.StatusEnd >= l.StatusStart && l.StatusEnd <= l.BodyStart &&
		l.BodyStart <= l.BodyEnd && l.BodyEnd <= len(m.Text) && l.OmittedBytes >= 0 && l.ContentParts >= 0
}

// Older files have no structured tool header. Treat their complete Text as an
// opaque projection rather than guess where user-supplied headings end.
func addLegacyToolLayouts(tr *Transcript) {
	if tr == nil {
		return
	}
	for i := range tr.Messages {
		m := &tr.Messages[i]
		if m.Role == "tool" && m.ToolLayout == nil {
			m.ToolLayout = &ToolLayout{Version: 1, BodyEnd: len(m.Text), HasContent: true, ContentParts: 1}
		}
	}
}

func canonicalToolParts(m ConversationMessage) (title, status, body string, omitted, parts int, hasContent bool) {
	l := m.ToolLayout
	title = m.Text[:l.TitleEnd]
	if l.StatusEnd > l.StatusStart {
		status = strings.TrimPrefix(m.Text[l.StatusStart:l.StatusEnd], "Status: ")
	}
	return title, status, m.Text[l.BodyStart:l.BodyEnd], l.OmittedBytes, l.ContentParts, l.HasContent
}

func setCanonicalToolRow(m *ConversationMessage, title, status, body string, omitted, parts int, hasContent bool) {
	r := &toolRow{title: title, status: status, contentParts: parts}
	if hasContent {
		r.content = []string{body}
	}
	text := r.text()
	fullBytes := len(text) + omitted
	prefixBytes := min(len(text), maxConversationToolText)
	omitted = fullBytes - prefixBytes
	text = text[:prefixBytes]
	if omitted > 0 {
		text += fmt.Sprintf("\n[%d more characters of this result are in the chat's log]", omitted)
	}
	layout := layoutForTool(r, text, fullBytes)
	layout.BodyEnd, layout.OmittedBytes = prefixBytes, omitted
	layout.TitleEnd = min(layout.TitleEnd, prefixBytes)
	layout.StatusStart = min(layout.StatusStart, prefixBytes)
	layout.StatusEnd = min(layout.StatusEnd, prefixBytes)
	layout.BodyStart = min(layout.BodyStart, prefixBytes)
	m.Text, m.ToolLayout = text, layout
}

func (h *History) recordRetiredTool(tr *Transcript, replay bool, callID string, isCall, snapshotProvider, snapshot bool, title, status string, content []string, visible func(string) string) bool {
	if replay || tr != h.saved {
		return false
	}
	p, found := h.retiredTools[callID]
	if !found {
		return false
	}
	h.lateToolUpdates++
	if isCall {
		delete(h.retiredTools, callID)
		return false
	}
	if p.index < 0 || p.index >= len(tr.Messages) || !validToolLayout(tr.Messages[p.index]) {
		// An older writer can remove the optional layout. Keep the old row
		// intact and show the correction as an additional tool event.
		r := &toolRow{title: title, status: status}
		r.appendContent(content)
		h.RecordMessageLocked(false, tr.SessionID, "tool", visible(r.text()), false, false)
		return true
	}
	m := &tr.Messages[p.index]
	oldTitle, oldStatus, body, omitted, parts, hasContent := canonicalToolParts(*m)
	if title == "" {
		title = oldTitle
	}
	if snapshotProvider && snapshot {
		if status == "" {
			status = oldStatus
		}
		setCanonicalToolRow(m, visible(title), status, visible(strings.Join(content, "\n")), 0, len(content), true)
		return true
	}
	if !snapshotProvider && terminalToolStatus(status) {
		if title != oldTitle {
			setCanonicalToolRow(m, title, oldStatus, body, omitted, parts, hasContent)
		}
		first := &toolRow{index: p.index, last: p.last}
		if first.last < first.index {
			first.last = first.index
		}
		h.insertToolEnding(tr, h.tools[tr], first, tr.SessionID, strings.Join(append([]string{"Status: " + status}, content...), "\n"))
		p.last = first.last
		h.retiredTools[callID] = p
		return true
	}
	if status == "" {
		status = oldStatus
	}
	addition := strings.Join(content, "\n")
	if !snapshotProvider && len(content) > 0 && parts > 0 {
		addition = "\n" + addition
	}
	addition = visible(addition)
	if omitted > 0 {
		omitted += len(addition)
	} else {
		body += addition
	}
	setCanonicalToolRow(m, title, status, body, omitted, parts+len(content), hasContent || len(content) > 0)
	return true
}
