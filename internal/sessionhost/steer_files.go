package sessionhost

import (
	"encoding/base64"
	"fmt"
	"mime"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"studio/internal/providers"
)

// A steer handed over through an agent's hooks is text, so the files
// attached to it go as absolute paths for the agent to read with its own
// file-reading tool. Only the kinds that tool is documented to read are
// carried: pictures (PNG, JPEG, GIF and WebP), PDFs and text, as Claude
// Code's tools reference says under "Read tool behavior"
// (https://code.claude.com/docs/en/tools-reference#read-tool-behavior).
// Paul approved this for Claude chats on 9 December 2026.

var steerPictureTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// steerFileKind says what a pasted or dropped file is called in the
// steering text, or false for a kind a steer does not carry.
func steerFileKind(at Attachment) (string, bool) {
	if at.Kind != "file" || at.Data == "" {
		return "", false
	}
	mt := strings.ToLower(strings.TrimSpace(at.MimeType))
	if mt == "" {
		mt = mime.TypeByExtension(strings.ToLower(filepath.Ext(at.Name)))
	}
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = strings.TrimSpace(mt[:i])
	}
	switch {
	case steerPictureTypes[mt]:
		return "picture", true
	case mt == "application/pdf":
		return "PDF", true
	case strings.HasPrefix(mt, "text/") || mt == "application/json":
		data, err := base64.StdEncoding.DecodeString(at.Data)
		if err != nil || !utf8.Valid(data) {
			return "", false
		}
		return "text file", true
	}
	return "", false
}

// hookCarriesFiles says a steer with these attachments can go through the
// agent's hooks, each attachment as a path.
func (t *TurnIO) hookCarriesFiles(s *Conversation, atts []Attachment) bool {
	if len(atts) == 0 || t.host.SaveSteerFile == nil || !providers.For(normalizeProvider(s.Provider())).HookSteerFiles {
		return false
	}
	for _, at := range atts {
		if _, ok := steerFileKind(at); !ok {
			return false
		}
	}
	return true
}

// steerFilesBody saves the attachments where the chat keeps its others and
// returns the steering text: the message, then the files' paths and what
// they are, with the request to read them before the next action.
func (t *TurnIO) steerFilesBody(s *Conversation, text string, doc *DocRef, atts []Attachment) (string, error) {
	bare, err := t.host.MakePrompt(s, text, doc, nil)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if message := strings.TrimSpace(t.promptText(&bare)); message != "" {
		b.WriteString(message)
		b.WriteString("\n\n")
	}
	if len(atts) == 1 {
		b.WriteString("The person attached a file to this message. Read it with your file-reading tool before your next action:")
	} else {
		b.WriteString("The person attached files to this message. Read each one with your file-reading tool before your next action:")
	}
	for _, at := range atts {
		kind, _ := steerFileKind(at)
		data, err := base64.StdEncoding.DecodeString(at.Data)
		if err != nil {
			return "", fmt.Errorf("%s could not be read: %v", at.Name, err)
		}
		p, err := t.host.SaveSteerFile(s, at.Name, data)
		if err != nil {
			return "", fmt.Errorf("%s could not be kept for the agent to read: %v", at.Name, err)
		}
		fmt.Fprintf(&b, "\n- %s (%s)", p, kind)
	}
	return b.String(), nil
}
