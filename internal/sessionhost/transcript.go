package sessionhost

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

//go:embed transcript.go
var TranscriptSource []byte

// TranscriptPath preserves the conversation file layout for a session ID.
func TranscriptPath(stateDir, id string) string {
	return filepath.Join(stateDir, "conversations", base64.RawURLEncoding.EncodeToString([]byte(id))+".json")
}

// ReadTranscript reads a persisted conversation and verifies its session ID.
func ReadTranscript(stateDir, id string) (*Transcript, error) {
	b, err := os.ReadFile(TranscriptPath(stateDir, id))
	if err != nil {
		return nil, errors.New("the complete chat history is unavailable; reopen the chat to load its history before changing provider")
	}
	var tr Transcript
	if json.Unmarshal(b, &tr) != nil || tr.SessionID != id {
		return nil, errors.New("the saved chat history is invalid")
	}
	return &tr, nil
}

// WriteTranscript replaces the persisted conversation. The caller serializes
// access to the transcript and its file, including the shared temporary path.
func WriteTranscript(stateDir string, tr *Transcript) error {
	if tr.Deleted {
		// Preserve the cleanup receipt in a tombstone so a failed removal can
		// be retried without resurrecting any conversation text.
		if tr.HandoffResource == nil {
			if old, err := ReadTranscript(stateDir, tr.SessionID); err == nil {
				tr.HandoffResource = old.HandoffResource
			}
		}
		if tr.HandoffResource != nil {
			if err := removeHistoryResource(stateDir, tr.HandoffResource); err != nil {
				return err
			}
		}
	}
	p := TranscriptPath(stateDir, tr.SessionID)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(p+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	digest := sha256.New()
	buffer := bufio.NewWriterSize(io.MultiWriter(file, digest), 64<<10)
	if err = writeTranscriptJSON(buffer, tr); err == nil {
		err = buffer.Flush()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Capture metadata after closing the writer, as os.WriteFile did, and
	// before publication. A later replacement must not label our metadata
	// with another writer's timestamp. Failure only disables this hint.
	info, _ := os.Stat(p + ".tmp")
	if err := os.Rename(p+".tmp", p); err != nil {
		return err
	}
	publishTranscriptMetadata(p, tr, info)
	var sum [sha256.Size]byte
	copy(sum[:], digest.Sum(nil))
	cacheConfirmation(p, sum, confirmationMetadata(tr))
	return nil
}

// writeTranscriptJSON lets encoding/json own the complete object shape and
// escaping. Only the nonempty history arrays in that small shape are replaced
// with their real elements, so no history-wide encoded buffer is needed.
func writeTranscriptJSON(w io.Writer, tr *Transcript) error {
	shape := *tr
	if len(shape.ParentHistory) != 0 {
		shape.ParentHistory = []ConversationMessage{{}}
	}
	if len(shape.Messages) != 0 {
		shape.Messages = []ConversationMessage{{}}
	}
	if len(shape.StartedQueueIDs) != 0 {
		shape.StartedQueueIDs = []string{""}
	}
	shell, err := json.Marshal(&shape)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(shell))
	if _, err = decoder.Token(); err != nil {
		return err
	}
	previous := 0
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var raw json.RawMessage
		if err = decoder.Decode(&raw); err != nil {
			return err
		}
		var emit func(io.Writer) error
		switch key {
		case "parentHistory":
			if len(tr.ParentHistory) != 0 {
				emit = func(w io.Writer) error { return writeTranscriptArray(w, tr.ParentHistory) }
			}
		case "messages":
			if len(tr.Messages) != 0 {
				emit = func(w io.Writer) error { return writeTranscriptArray(w, tr.Messages) }
			}
		case "startedQueueIds":
			if len(tr.StartedQueueIDs) != 0 {
				emit = func(w io.Writer) error { return writeTranscriptArray(w, tr.StartedQueueIDs) }
			}
		}
		if emit == nil {
			continue
		}
		end := int(decoder.InputOffset())
		start := end - len(raw)
		if err = writeTranscriptBytes(w, shell[previous:start]); err != nil {
			return err
		}
		if err = emit(w); err != nil {
			return err
		}
		previous = end
	}
	return writeTranscriptBytes(w, shell[previous:])
}

func writeTranscriptArray[T any](w io.Writer, rows []T) error {
	if err := writeTranscriptBytes(w, []byte{'['}); err != nil {
		return err
	}
	for i := range rows {
		if i != 0 {
			if err := writeTranscriptBytes(w, []byte{','}); err != nil {
				return err
			}
		}
		encoded, err := json.Marshal(rows[i])
		if err != nil {
			return err
		}
		if err = writeTranscriptBytes(w, encoded); err != nil {
			return err
		}
	}
	return writeTranscriptBytes(w, []byte{']'})
}

func writeTranscriptBytes(w io.Writer, data []byte) error {
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}
