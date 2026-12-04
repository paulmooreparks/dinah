package sessionhost

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
)

// ReadTranscriptHead reads the metadata preceding messages in a saved JSON
// transcript. It does not validate or decode the message body. Older writers
// placed parentHistory before deleted; that array is skipped with fixed memory.
func ReadTranscriptHead(stateDir, id string) (*TranscriptHead, error) {
	h, err := readTranscriptHeadPath(TranscriptPath(stateDir, id), false)
	if err == nil && h.SessionID != id {
		return nil, errors.New("saved conversation identity differs")
	}
	return h, err
}

// ReadTranscriptWorkspace stops as soon as the identity and workspace have
// been read. Routing does not require inherited history or message validation.
func ReadTranscriptWorkspace(stateDir, id string) (string, error) {
	h, err := readTranscriptHeadPath(TranscriptPath(stateDir, id), true)
	if err != nil {
		return "", err
	}
	if h.SessionID != id {
		return "", errors.New("saved conversation identity differs")
	}
	return h.Workspace, nil
}

func readTranscriptHeadPath(path string, workspaceOnly bool) (*TranscriptHead, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readTranscriptHead(f, workspaceOnly)
}

func readTranscriptHead(r io.Reader, workspaceOnly bool) (*TranscriptHead, error) {
	s := headScanner{r: bufio.NewReaderSize(r, 4096)}
	h := &TranscriptHead{}
	if c, err := s.nonspace(); err != nil || c != '{' {
		return nil, errors.New("invalid saved conversation header")
	}
	workspaceSeen := false
	for {
		c, err := s.nonspace()
		if err != nil {
			return nil, err
		}
		if c == '}' {
			return h, nil
		}
		if c != '"' {
			return nil, errors.New("invalid saved conversation header key")
		}
		raw, err := s.value(c, true)
		if err != nil {
			return nil, err
		}
		var key string
		if err = json.Unmarshal(raw, &key); err != nil {
			return nil, err
		}
		if c, err = s.nonspace(); err != nil || c != ':' {
			return nil, errors.New("invalid saved conversation header separator")
		}
		// Transcript.Messages is the final field of the persisted transcript.
		// Its body can be arbitrarily large and belongs to the full reader.
		if key == "messages" {
			return h, nil
		}
		var target any
		switch key {
		case "sessionId":
			target = &h.SessionID
		case "provider":
			target = &h.Provider
		case "workspace":
			target = &h.Workspace
			workspaceSeen = true
		case "parentSessionId":
			target = &h.ParentSessionID
		case "deleted":
			target = &h.Deleted
		case "pendingHandoff":
			target = &h.PendingHandoff
		}
		c, err = s.nonspace()
		if err != nil {
			return nil, err
		}
		raw, err = s.value(c, target != nil)
		if err != nil {
			return nil, err
		}
		if target != nil {
			if err = json.Unmarshal(raw, target); err != nil {
				return nil, err
			}
		}
		if workspaceOnly && workspaceSeen && h.SessionID != "" {
			return h, nil
		}
		if c, err = s.nonspace(); err != nil || (c != ',' && c != '}') {
			return nil, errors.New("invalid saved conversation header delimiter")
		}
		if c == '}' {
			return h, nil
		}
	}
}

type headScanner struct{ r *bufio.Reader }

func (s *headScanner) nonspace() (byte, error) {
	for {
		c, err := s.r.ReadByte()
		if err != nil || (c != ' ' && c != '\t' && c != '\r' && c != '\n') {
			return c, err
		}
	}
}

// value discards nested payloads without retaining their strings or arrays.
// Only selected scalar metadata and keys are retained, each capped at 256 KiB.
func (s *headScanner) value(first byte, keep bool) ([]byte, error) {
	var raw []byte
	var stack [10000]byte
	depth := 0
	quoted, escaped := false, false
	c := first
	for {
		if keep {
			if len(raw) >= 256<<10 {
				return nil, errors.New("saved conversation header field exceeds 256 KiB")
			}
			raw = append(raw, c)
		}
		if quoted {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				quoted = false
				if depth == 0 {
					return raw, nil
				}
			}
		} else {
			switch c {
			case '"':
				quoted = true
			case '[', '{':
				if depth == len(stack) {
					return nil, errors.New("saved conversation nesting exceeds limit")
				}
				stack[depth] = c
				depth++
			case ']', '}':
				if depth == 0 || (c == ']' && stack[depth-1] != '[') || (c == '}' && stack[depth-1] != '{') {
					return nil, errors.New("invalid saved conversation payload nesting")
				}
				depth--
				if depth == 0 {
					return raw, nil
				}
			}
		}
		next, err := s.r.ReadByte()
		if err != nil {
			return nil, err
		}
		if !quoted && depth == 0 && (next == ',' || next == '}' || next == ' ' || next == '\n' || next == '\r' || next == '\t') {
			if err := s.r.UnreadByte(); err != nil {
				return nil, err
			}
			return raw, nil
		}
		c = next
	}
}
