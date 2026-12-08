// Package foundation stores fresh-profile chat history with bounded reads.
package foundation

import (
	"context"
	"encoding/json"
	"errors"
	"io"
)

const ChunkBytes = 64 << 10
const MetadataBytes = 8 << 10
const MarkerName = "foundation-format.json"

var ErrProfileFormat = errors.New("a marked fresh foundation profile is required")
var ErrIncompleteReplay = errors.New("the event has an incomplete prior append")
var ErrInvalid = errors.New("invalid foundation request")

type Chat struct {
	HistoryUnavailable bool   `json:"historyUnavailable,omitempty"`
	Head               bool   `json:"head"`
	UpdatedAt          string `json:"updatedAt,omitempty"`
	Model              string `json:"model,omitempty"`
	Provider           string `json:"provider,omitempty"`
	ID                 string `json:"id"`
	Workspace          string `json:"workspace"`
	Title              string `json:"title"`
	ActiveSessionID    string `json:"activeSessionId"`
	Generation         int64  `json:"generation,string"`
}
type ProviderSession struct {
	ID, ChatID, Provider, NativeID, Model string
	Options                               json.RawMessage
}
type MessageKey struct {
	ChatID string `json:"chatId"`
	Seq    int64  `json:"seq,string"`
}
type MessageInput struct {
	ChatID, SessionID, EventID, Role, Kind, Time string
	Metadata                                     json.RawMessage
	Text                                         io.Reader
	// Content contains additional typed tool input/output or structured content.
	// Readers are streamed one at a time; values are never joined in memory.
	Content map[string]io.Reader
}
type Message struct {
	MessageKey
	SessionID string          `json:"sessionId"`
	EventID   string          `json:"eventId"`
	Role      string          `json:"role"`
	Kind      string          `json:"kind"`
	Time      string          `json:"time"`
	Metadata  json.RawMessage `json:"metadata"`
	Complete  bool            `json:"complete"`
	Text      string          `json:"text"`
	TextBytes int64           `json:"textBytes,string"`
}
type Page struct {
	Messages  []Message `json:"messages"`
	HasBefore bool      `json:"hasBefore"`
	Before    int64     `json:"before,string"`
}
type TextRange struct {
	Text string `json:"text"`
	Next int64  `json:"next,string"`
	Done bool   `json:"done"`
}

// Appender is the shared capture and test-loader boundary.
type Appender interface {
	AppendMessage(context.Context, MessageInput) (MessageKey, error)
}
