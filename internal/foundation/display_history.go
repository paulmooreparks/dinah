package foundation

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
)

type DisplayHistoryItem struct {
	DisplayItem
	Fence  int64  `json:"fence,string"`
	Before string `json:"-"`
}

type DisplayHistoryPage struct {
	Items              []DisplayHistoryItem `json:"items"`
	Before             string               `json:"before"`
	HasBefore          bool                 `json:"hasBefore"`
	Complete           bool                 `json:"complete"`
	Backfilling        bool                 `json:"backfilling"`
	Warning            string               `json:"warning,omitempty"`
	HistoryUnavailable bool                 `json:"historyUnavailable,omitempty"`
}

type displayHistoryCursor struct {
	Destination string `json:"destination"`
	Through     int64  `json:"through,string"`
	Segment     string `json:"segment"`
	Fence       int64  `json:"fence,string"`
	Before      int64  `json:"before,string"`
}

// ReadDisplayHistory holds the destination admission lease while resolving and
// reading its original, fenced source segments. Lifecycle callbacks must use
// their own serialized scope rather than calling this entry point recursively.
func (s *Store) ReadDisplayHistory(ctx context.Context, destination, before string, limit int) (out DisplayHistoryPage, err error) {
	out.Items = []DisplayHistoryItem{}
	if err := wholeHistoryScopeAllowed(ctx); err != nil {
		return out, err
	}
	if limit < 1 || limit > 64 || len(before) > 32<<10 {
		return out, ErrInvalid
	}
	release, err := s.acquireHistoryRead(ctx, destination)
	if err != nil {
		return out, err
	}
	defer release()
	ctx, expire := s.serializedHistoryContext(ctx, destination)
	defer expire()
	segments, err := s.HistorySegments(ctx, destination, 0)
	if err != nil {
		return out, err
	}
	index := len(segments) - 1
	through := segments[index].Through
	itemBefore := int64(0)
	if before != "" {
		body, e := base64.RawURLEncoding.DecodeString(before)
		var c displayHistoryCursor
		if e != nil || json.Unmarshal(body, &c) != nil || c.Destination != destination || c.Through < 0 || c.Through > through || c.Before < 0 {
			return out, ErrInvalid
		}
		through = c.Through
		segments[len(segments)-1].Through = through
		index = -1
		for i, segment := range segments {
			if segment.ChatID == c.Segment && segment.Through == c.Fence {
				index = i
				break
			}
		}
		if index < 0 {
			return out, ErrHandoffDenied
		}
		itemBefore = c.Before
	}
	out.Complete = true
	// At most 100 indexed metadata reads propagate ancestor reconstruction state
	// even when the current page contains only destination items.
	for _, segment := range segments {
		var unavailable bool
		if e := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM imported_unavailable_history WHERE chat_id=?)`, segment.ChatID).Scan(&unavailable); e != nil {
			return out, e
		}
		if unavailable {
			out.HistoryUnavailable = true
			out.Complete = false
		}
		if segment.Through == 0 {
			continue
		}
		var watermark int64
		var failure string
		e := s.db.QueryRowContext(ctx, `SELECT through_seq,error FROM display_state WHERE chat_id=?`, segment.ChatID).Scan(&watermark, &failure)
		if errors.Is(e, sql.ErrNoRows) {
			watermark = 0
		} else if e != nil {
			return out, e
		}
		if failure != "" {
			out.Complete = false
			out.Warning = failure
		}
		if watermark < segment.Through {
			out.Complete = false
			if failure == "" {
				out.Backfilling = true
				s.requestDisplay(ctx, segment.ChatID)
			}
		}
	}
	if out.Backfilling && out.Warning == "" {
		out.Warning = "Display reconstruction is in progress."
	}
	if out.HistoryUnavailable && out.Warning == "" {
		out.Warning = "The original saved history was unavailable when this chat was imported."
	}
	setCursor := func(i int, item int64) {
		c := displayHistoryCursor{destination, through, segments[i].ChatID, segments[i].Through, item}
		body, _ := json.Marshal(c)
		out.Before = base64.RawURLEncoding.EncodeToString(body)
		out.HasBefore = true
	}
	pageBytes := 8 << 10
	for index >= 0 {
		segment := segments[index]
		if segment.Through == 0 {
			index--
			itemBefore = 0
			continue
		}
		var page DisplayPage
		e := s.WithHistorySegmentRead(ctx, destination, segment.ChatID, segment.Through, func(scoped context.Context) error {
			var e error
			page, e = s.ReadDisplayItems(scoped, segment.ChatID, segment.Through, itemBefore, limit-len(out.Items))
			return e
		})
		if e != nil {
			return out, e
		}
		for i := len(page.Items) - 1; i >= 0; i-- {
			c := displayHistoryCursor{destination, through, segment.ChatID, segment.Through, page.Items[i].Seq}
			cursorBody, _ := json.Marshal(c)
			item := DisplayHistoryItem{DisplayItem: page.Items[i], Fence: segment.Through, Before: base64.RawURLEncoding.EncodeToString(cursorBody)}
			body, e := json.Marshal(item)
			if e != nil {
				return out, e
			}
			if pageBytes+len(body)+1 > 256<<10 {
				setCursor(index, itemBefore)
				slices.Reverse(out.Items)
				return out, nil
			}
			pageBytes += len(body) + 1
			out.Items = append(out.Items, item)
			itemBefore = item.Seq
		}
		if page.HasBefore {
			setCursor(index, itemBefore)
			break
		}
		index--
		itemBefore = 0
		if len(out.Items) == limit {
			for index >= 0 && segments[index].Through == 0 {
				index--
			}
			if index >= 0 {
				setCursor(index, 0)
			}
			break
		}
	}
	slices.Reverse(out.Items)
	return out, nil
}

// ReadDisplayHistoryText authorizes the original item key and exact segment
// fence under the visible owner's admission lease before reading derived text.
func (s *Store) ReadDisplayHistoryText(ctx context.Context, destination string, key MessageKey, fence, offset int64) (TextRange, error) {
	var out TextRange
	err := s.WithHistorySegmentRead(ctx, destination, key.ChatID, fence, func(scoped context.Context) error {
		var e error
		out, e = s.ReadDisplayText(scoped, key, fence, offset)
		return e
	})
	return out, err
}
