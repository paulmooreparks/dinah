package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"

	"studio/internal/foundation"
	"studio/internal/sessionhost"
)

// This renderer consumes the same ownership resolver as the display reader.
// The store supplies a bounded synchronous reader for each original message.
func (a *App) writeFoundationInheritedMarkdownThrough(ctx context.Context, chat foundation.Chat, through int64, w io.Writer) error {
	if through < 0 {
		return foundation.ErrInvalid
	}
	if _, err := fmt.Fprintf(w, "# %s\n\nSaved conversation history\n", chat.Title); err != nil {
		return err
	}
	return a.foundation.StreamHistory(ctx, chat.ID, through, func(_ foundation.HistorySegment, r *foundation.HistoryMessageReader) error {
		m := r.Message
		header := sessionhost.ConversationMessage{Role: m.Role, Provider: r.Provider.Provider}
		if len(m.Metadata) > 0 {
			var meta struct {
				Delivered *sessionhost.DeliveredMessage `json:"delivered"`
			}
			if err := json.Unmarshal(m.Metadata, &meta); err != nil {
				return err
			}
			header.Delivered = meta.Delivered
		}
		return sessionhost.RenderHistoryMarkdownMessage(w, header, providerName, func(w io.Writer) error {
			if !m.Complete {
				if _, err := io.WriteString(w, "[Interrupted message: only the captured prefix is available.]\n\n"); err != nil {
					return err
				}
			}
			if err := r.WriteText("text", w); err != nil {
				return err
			}
			kinds, err := r.ContentKinds()
			if err != nil {
				return err
			}
			for _, kind := range kinds {
				if kind == "text" || kind == "ask_reply" {
					continue
				}
				bytes, err := r.FieldBytes(kind)
				if err != nil {
					return err
				}
				if bytes == 0 {
					continue
				}
				if _, err = fmt.Fprintf(w, "\n\n### %s\n\n", kind); err != nil {
					return err
				}
				if err = r.WriteText(kind, w); err != nil {
					return err
				}
			}
			after := int64(-1)
			for {
				pictures, err := r.Pictures(after)
				if err != nil {
					return err
				}
				for _, picture := range pictures {
					file, err := r.OpenPicture(picture.Hash)
					if err != nil {
						return err
					}
					path := filepath.ToSlash(file.Name())
					file.Close()
					if !strings.HasPrefix(path, "/") {
						path = "/" + path
					}
					link := (&url.URL{Scheme: "file", Path: path}).String()
					if _, err = fmt.Fprintf(w, "\n\n![Attached image](%s)\n", link); err != nil {
						return err
					}
					after = picture.Position
				}
				if len(pictures) < 32 {
					return nil
				}
			}
		})
	})
}
