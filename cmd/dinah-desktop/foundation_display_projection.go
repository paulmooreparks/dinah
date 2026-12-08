package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"math/big"
	"net/url"
	"slices"
	"strconv"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

type foundationProjectedSource struct {
	Chat  string `json:"chat"`
	Seq   int64  `json:"seq,string"`
	Fence int64  `json:"fence,string"`
	Raw   bool   `json:"raw,omitempty"`
}
type foundationProjectedCursor struct {
	Before        string                     `json:"before"`
	Picture       *foundationProjectedSource `json:"picture,omitempty"`
	SourceBefore  int64                      `json:"sourceBefore,string"`
	PictureBefore int64                      `json:"pictureBefore,string"`
}

func foundationToken(v any) string {
	body, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(body)
}
func foundationDecode(token string, v any) error {
	if len(token) > 32<<10 {
		return foundation.ErrInvalid
	}
	body, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || json.Unmarshal(body, v) != nil {
		return foundation.ErrInvalid
	}
	return nil
}
func (a *App) ReadChatDisplay(id string) (foundationDisplay, error) {
	return a.foundationProjectedPage(id, foundationProjectedCursor{})
}
func (a *App) ReadChatDisplayBefore(id, before string) (foundationDisplay, error) {
	var cursor foundationProjectedCursor
	if err := foundationDecode(before, &cursor); err != nil {
		return foundationDisplay{}, err
	}
	if cursor.Before == "" {
		return foundationDisplay{}, foundation.ErrInvalid
	}
	return a.foundationProjectedPage(id, cursor)
}

func (a *App) foundationProjectedPage(id string, cursor foundationProjectedCursor) (out foundationDisplay, err error) {
	out = foundationDisplay{Messages: []foundationDisplayMessage{}, Local: true}
	if a.foundation == nil {
		return out, foundation.ErrProfileFormat
	}
	ctx := context.Background()
	// Capture before reading storage. A complete projection covers this
	// boundary; events recorded during the read still require replay.
	live := a.session(id)
	if live != nil {
		out.StreamGen, out.StreamThrough = live.StreamPosition()
	}
	// Read recovery status before paging so a concurrent commit cannot mark an older page complete.
	incomplete, e := a.foundation.ImportedHistoryIncomplete(ctx, id)
	if e != nil {
		return out, e
	}
	var items []foundation.DisplayHistoryItem
	if cursor.Picture != nil {
		p := cursor.Picture
		// The picture read below authorizes the original key and exact fence.
		items = []foundation.DisplayHistoryItem{{DisplayItem: foundation.DisplayItem{Message: foundation.Message{MessageKey: foundation.MessageKey{ChatID: p.Chat, Seq: p.Seq}, Role: "context", Complete: true}}, Fence: p.Fence, Before: cursor.Before}}
		out.Complete = true
		out.HasBefore = true
		out.Before = foundationToken(foundationProjectedCursor{Before: cursor.Before})
	} else {
		page, e := a.foundation.ReadDisplayHistory(ctx, id, cursor.Before, 64)
		if e != nil {
			return out, e
		}
		items = page.Items
		out.Complete = page.Complete
		out.Backfilling = page.Backfilling
		out.Warning = page.Warning
		out.HistoryUnavailable = page.HistoryUnavailable
		out.HasBefore = page.HasBefore
		if page.Before != "" {
			out.Before = foundationToken(foundationProjectedCursor{Before: page.Before})
		}
	}
	if incomplete {
		out.Complete = false
		if out.Warning == "" {
			out.Warning = "The imported conversation is incomplete."
		}
	}
	out.Available = true
	out.Recoverable = true
	pageBytes := 32 << 10
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		source := foundationProjectedSource{Chat: item.ChatID, Seq: item.Seq, Fence: item.Fence}
		seq := foundationToken([]string{item.ChatID, strconv.FormatInt(item.Seq, 10)})
		v := foundationDisplayMessage{Foundation: true, IsolatedItem: item.Standalone, Seq: string(seq), Role: item.Role, Text: item.Text, Kind: item.Kind, Time: item.Time, SessionID: id, ProviderSessionID: item.SessionID, MessageComplete: item.Complete, PicturePart: cursor.Picture != nil}
		p, e := a.foundation.HistoryProviderAtFence(ctx, id, item.MessageKey, item.Fence)
		if e != nil {
			return out, e
		}
		v.Provider, v.ProviderSessionID = p.Provider, p.ID
		if cursor.Picture == nil {
			var meta struct {
				NativeTurn string                        `json:"nativeTurn"`
				NativeItem string                        `json:"nativeItem"`
				SteerID    string                        `json:"steerId"`
				SteerState string                        `json:"steerState"`
				HostTurn   *uint64                       `json:"hostTurn"`
				Delivered  *sessionhost.DeliveredMessage `json:"delivered"`
			}
			if json.Unmarshal(item.Metadata, &meta) == nil {
				v.SteerID, v.SteerState, v.Delivered = meta.SteerID, meta.SteerState, meta.Delivered
				if meta.HostTurn != nil {
					v.HostTurn = strconv.FormatUint(*meta.HostTurn, 10)
				}
				if !item.Standalone && meta.NativeTurn != "" && meta.NativeItem != "" {
					turn, _ := json.Marshal([]string{item.SessionID, v.HostTurn, meta.NativeTurn})
					v.TurnID = string(turn)
					v.ItemID = meta.NativeItem
					v.ContentMode = "snapshot"
				}
			}
			if item.Role == "tool" {
				v.ToolOutput = true
				v.ToolCallID = item.ToolID
				v.ToolTitle = item.Title
				v.ToolStatus = item.Status
				v.ToolCommand = item.Command
			}
			if item.Role != "tool" && item.TextBytes > int64(len(v.Text)) && item.TextBytes <= 3*foundationOrdinaryTextUnits {
				part, e := a.foundation.ReadDisplayHistoryText(ctx, id, item.MessageKey, item.Fence, 0)
				if e != nil {
					return out, e
				}
				if int64(len(part.Text)) > item.TextBytes {
					part.Text = part.Text[:item.TextBytes]
				}
				units := 0
				for _, r := range part.Text {
					units++
					if r > 0xffff {
						units++
					}
				}
				if part.Done && units <= foundationOrdinaryTextUnits {
					v.Text = part.Text
				}
			}
			if item.TextBytes > int64(len(v.Text)) {
				v.TextSource = &foundationTextSource{Token: foundationToken(source), Offset: strconv.Itoa(len(v.Text)), Bytes: strconv.FormatInt(item.TextBytes, 10)}
			}
		}
		pictures, more, e := a.foundation.ReadDisplayHistoryPictures(ctx, id, item.MessageKey, item.Fence, cursor.SourceBefore, cursor.PictureBefore)
		if e != nil {
			return out, e
		}
		imageBytes := 0
		rowBody, e := json.Marshal(v)
		if e != nil {
			return out, e
		}
		imageBudget := min(128<<10, (250<<10)-pageBytes-len(rowBody)-2048)
		var last foundation.DisplayPicture
		for _, p := range pictures {
			ref := foundationImage{URL: "/foundation/picture?chat=" + url.QueryEscape(id) + "&source=" + url.QueryEscape(p.ChatID) + "&seq=" + strconv.FormatInt(p.Seq, 10) + "&fence=" + strconv.FormatInt(item.Fence, 10) + "&hash=" + p.Hash, Key: p.ChatID + ":" + strconv.FormatInt(p.Seq, 10) + ":" + p.Hash, MimeType: p.MediaType}
			body, _ := json.Marshal(ref)
			if imageBytes+len(body) > imageBudget {
				more = true
				break
			}
			file, e := a.foundation.OpenHistoryPictureAtFence(ctx, id, p.MessageKey, item.Fence, p.Hash)
			if e != nil {
				return out, e
			}
			config, _, e := image.DecodeConfig(file)
			file.Close()
			if e == nil {
				ref.Width, ref.Height = config.Width, config.Height
			}
			imageBytes += len(body)
			v.Images = append(v.Images, ref)
			last = p
		}
		if len(pictures) > 0 && len(v.Images) == 0 {
			if len(out.Messages) == 0 {
				return out, foundation.ErrInvalid
			}
			out.HasBefore = true
			break
		}
		slices.Reverse(v.Images)
		body, e := json.Marshal(v)
		if e != nil {
			return out, e
		}
		if pageBytes+len(body) > 250<<10 {
			if len(out.Messages) == 0 {
				return out, foundation.ErrInvalid
			}
			out.HasBefore = true
			break
		}
		pageBytes += len(body)
		out.Messages = append(out.Messages, v)
		out.Before = foundationToken(foundationProjectedCursor{Before: item.Before})
		if more {
			out.HasBefore = true
			out.Before = foundationToken(foundationProjectedCursor{Before: item.Before, Picture: &source, SourceBefore: last.Seq, PictureBefore: last.Position})
			break
		}
	}
	slices.Reverse(out.Messages)
	if !out.Complete {
		// Reconstruction has no proven event coverage yet.
		out.StreamGen, out.StreamThrough = "", 0
	}
	if live != nil {
		work := live.FoundationWork()
		out.Work = &work
	}
	return out, nil
}

func (a *App) readFoundationProjectedText(q foundationTextRequest) (foundation.TextRange, error) {
	var source foundationProjectedSource
	if err := foundationDecode(q.Source, &source); err != nil {
		return foundation.TextRange{}, err
	}
	offset, err := strconv.ParseInt(q.Offset, 10, 64)
	if err != nil || offset < 0 {
		return foundation.TextRange{}, foundation.ErrInvalid
	}
	if source.Raw {
		return a.foundation.ReadHistoryTextAtFence(context.Background(), q.ChatID, foundation.MessageKey{ChatID: source.Chat, Seq: source.Seq}, source.Fence, "text", offset)
	}
	return a.foundation.ReadDisplayHistoryText(context.Background(), q.ChatID, foundation.MessageKey{ChatID: source.Chat, Seq: source.Seq}, source.Fence, offset)
}

type foundationProjectedPrompt struct {
	Seq   string `json:"seq"`
	Order string `json:"order"`
	Bytes int64  `json:"bytes,string"`
}

func (a *App) foundationProjectedPrompts(id, cursor string, newer bool) ([]foundationProjectedPrompt, error) {
	if a.foundation == nil {
		return nil, foundation.ErrProfileFormat
	}
	var source foundationProjectedSource
	if cursor != "" {
		if err := foundationDecode(cursor, &source); err != nil {
			return nil, err
		}
	}
	refs, err := a.foundation.ReadHistoryPrompts(context.Background(), id, source.Chat, source.Seq, source.Fence, newer)
	if err != nil {
		return nil, err
	}
	out := []foundationProjectedPrompt{}
	encodedBytes := 128
	for _, ref := range refs {
		order := new(big.Int).Lsh(big.NewInt(int64(ref.Segment)), 63)
		order.Add(order, big.NewInt(ref.Seq))
		token := foundationToken(foundationProjectedSource{Chat: ref.ChatID, Seq: ref.Seq, Fence: ref.Fence, Raw: true})
		value := foundationProjectedPrompt{Seq: token, Order: order.String(), Bytes: ref.Bytes}
		body, _ := json.Marshal(value)
		if encodedBytes+len(body) > 250<<10 {
			break
		}
		encodedBytes += len(body) + 1
		out = append(out, value)
	}
	return out, nil
}
