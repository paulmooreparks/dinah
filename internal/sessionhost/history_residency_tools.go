package sessionhost

import (
	"crypto/sha256"
	"errors"
	"strings"
)

// Descriptors contain offsets and counters, never strings backed by tool output
// or pointers into a transcript. The persisted row remains the payload owner.
type historyTextSpan struct{ start, end int }
type historyToolDescriptor struct {
	callID                    string
	index, last               int
	title, status             historyTextSpan
	content                   []historyTextSpan
	outputBytes, contentParts int
	shared, finished          bool
	digest                    [sha256.Size]byte
}

func historySpan(text, field string) (historyTextSpan, bool) {
	start := strings.Index(text, field)
	return historyTextSpan{start, start + len(field)}, start >= 0
}

func describeHistoryTools(h *History) ([]historyToolDescriptor, bool) {
	var descriptors []historyToolDescriptor
	for tr, rows := range h.tools {
		if tr != h.saved {
			return nil, false
		}
		for callID, row := range rows {
			if (!row.finished && !terminalToolStatus(row.status)) || row.index < 0 || row.index >= len(tr.Messages) {
				return nil, false
			}
			text := tr.Messages[row.index].Text
			title, titleOK := historySpan(text, row.title)
			status, statusOK := historySpan(text, row.status)
			if !titleOK || !statusOK {
				return nil, false
			}
			d := historyToolDescriptor{callID: strings.Clone(callID), index: row.index, last: row.last, title: title, status: status,
				outputBytes: row.outputBytes, contentParts: row.contentParts, shared: row.shared, finished: row.finished, digest: sha256.Sum256([]byte(text))}
			if row.content != nil {
				d.content = make([]historyTextSpan, len(row.content))
			}
			for i, part := range row.content {
				span, ok := historySpan(text, part)
				// A redacted or truncated raw accumulator is not reconstructible.
				// Keep that conversation resident rather than discard its state.
				if !ok {
					return nil, false
				}
				d.content[i] = span
			}
			descriptors = append(descriptors, d)
		}
	}
	return descriptors, true
}

func restoreHistoryTools(tr *Transcript, descriptors []historyToolDescriptor) (map[*Transcript]map[string]*toolRow, error) {
	if len(descriptors) == 0 {
		return nil, nil
	}
	rows := make(map[string]*toolRow, len(descriptors))
	for _, d := range descriptors {
		// Snapshot tools use index only and leave last at its zero value.
		// Merged tools use last for their separately inserted ending row.
		if d.index < 0 || d.index >= len(tr.Messages) || d.last < 0 || d.last >= len(tr.Messages) {
			return nil, errors.New("chat tool history changed while unloaded; reopen the chat")
		}
		text := tr.Messages[d.index].Text
		if sha256.Sum256([]byte(text)) != d.digest {
			return nil, errors.New("chat tool history changed while unloaded; reopen the chat")
		}
		r := &toolRow{index: d.index, last: d.last, title: text[d.title.start:d.title.end], status: text[d.status.start:d.status.end],
			outputBytes: d.outputBytes, contentParts: d.contentParts, shared: d.shared, finished: d.finished}
		if d.content != nil {
			r.content = make([]string, len(d.content))
		}
		for i, span := range d.content {
			r.content[i] = text[span.start:span.end]
		}
		rows[d.callID] = r
	}
	return map[*Transcript]map[string]*toolRow{tr: rows}, nil
}
