package foundation

import "context"

type HistoryPromptReference struct {
	MessageKey
	Fence   int64
	Segment int
	Bytes   int64
}

// ReadHistoryPrompts returns at most 32 original prompt keys across the same
// authorized segments as display and export, without reading their bodies.
func (s *Store) ReadHistoryPrompts(ctx context.Context, destination, source string, seq, fence int64, newer bool) ([]HistoryPromptReference, error) {
	if err := wholeHistoryScopeAllowed(ctx); err != nil {
		return nil, err
	}
	release, err := s.acquireHistoryRead(ctx, destination)
	if err != nil {
		return nil, err
	}
	defer release()
	segments, err := s.HistorySegments(ctx, destination, 0)
	if err != nil {
		return nil, err
	}
	index := len(segments) - 1
	if newer {
		index = 0
	}
	if source != "" {
		if err = s.AuthorizeHistoryMessageAtFence(ctx, destination, MessageKey{source, seq}, fence); err != nil {
			return nil, err
		}
		index = -1
		for i, segment := range segments {
			if segment.ChatID == source {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, ErrHandoffDenied
		}
	} else if seq != 0 || fence != 0 {
		return nil, ErrInvalid
	}
	comparison, order, step := "<", "DESC", -1
	if newer {
		comparison, order, step = ">", "ASC", 1
	}
	out := []HistoryPromptReference{}
	for index >= 0 && index < len(segments) && len(out) < 32 {
		segment := segments[index]
		if segment.Through > 0 {
			boundary := int64(0)
			if !newer {
				boundary = 1<<63 - 1
			}
			if segment.ChatID == source {
				boundary = seq
			}
			rows, e := s.db.QueryContext(ctx, `SELECT seq,text_bytes FROM messages WHERE chat_id=? AND role='you' AND seq<=? AND seq`+comparison+`? ORDER BY seq `+order+` LIMIT ?`, segment.ChatID, segment.Through, boundary, 32-len(out))
			if e != nil {
				return nil, e
			}
			for rows.Next() {
				ref := HistoryPromptReference{MessageKey: MessageKey{ChatID: segment.ChatID}, Fence: segment.Through, Segment: index}
				if e = rows.Scan(&ref.Seq, &ref.Bytes); e != nil {
					rows.Close()
					return nil, e
				}
				out = append(out, ref)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return nil, e
			}
		}
		index += step
	}
	return out, nil
}
