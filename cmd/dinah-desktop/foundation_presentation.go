package main

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"studio/internal/foundation"
)

// Match bounded-text.js, whose length threshold counts UTF-16 code units.
const foundationOrdinaryTextUnits = 16384

// foundationOrdinaryText assembles only a single small message, never history.
// One UTF-16 code unit needs at most three UTF-8 bytes. Larger messages stay
// on the existing preview/ranged-text path without reading their bodies.
func (a *App) foundationOrdinaryText(m foundation.Message) (string, error) {
	if m.TextBytes <= int64(len(m.Text)) || m.TextBytes > 3*foundationOrdinaryTextUnits {
		return m.Text, nil
	}
	part, err := a.foundation.ReadText(context.Background(), m.MessageKey, "text", 0)
	if err != nil {
		return "", err
	}
	if int64(len(part.Text)) < m.TextBytes {
		return "", foundation.ErrInvalid
	}
	// A live append after the metadata read must not widen this message fence.
	text := part.Text[:m.TextBytes]
	if !utf8.ValidString(text) {
		return "", foundation.ErrInvalid
	}
	units := 0
	for _, r := range text {
		units++
		if r > 0xffff {
			units++
		}
		if units > foundationOrdinaryTextUnits {
			return m.Text, nil
		}
	}
	return text, nil
}

// Typed fields already exist in the profile. Do not truncate identities: a
// truncated value could merge unrelated calls. Oversized fields stay absent
// from the small presentation and remain available in the complete export.
func (a *App) foundationSmallTyped(m foundation.Message, kind string) (string, error) {
	if !m.Complete {
		return "", nil
	}
	part, err := a.foundation.ReadText(context.Background(), m.MessageKey, kind, 0)
	if err != nil {
		return "", err
	}
	if !part.Done || len(part.Text) > foundation.MetadataBytes {
		return "", nil
	}
	return part.Text, nil
}

func (a *App) foundationToolPresentation(m foundation.Message, v *foundationDisplayMessage) error {
	id, err := a.foundationSmallTyped(m, "tool_id")
	if err != nil {
		return err
	}
	v.ToolCallID = id
	input, err := a.foundationSmallTyped(m, "tool_input")
	if err != nil {
		return err
	}
	var command struct {
		Command string `json:"command"`
	}
	if input != "" && json.Unmarshal([]byte(input), &command) == nil {
		v.ToolCommand = command.Command
	}
	// toolLocked writes title, then an optional Status line, then a blank
	// line and result content. Only the header supplies presentation status.
	header, _, _ := strings.Cut(v.Text, "\n\n")
	title, rest, hasLine := strings.Cut(header, "\n")
	v.ToolTitle = title
	if hasLine && strings.HasPrefix(rest, "Status: ") {
		v.ToolStatus, _, _ = strings.Cut(strings.TrimPrefix(rest, "Status: "), "\n")
	}
	return nil
}
