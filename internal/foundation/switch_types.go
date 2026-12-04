package foundation

import (
	"context"
	"encoding/json"
	"io"

	"studio/internal/acp"
)

type SwitchPhase string

const (
	SwitchEndTurn         SwitchPhase = "end-turn"
	SwitchExportHistory   SwitchPhase = "export"
	SwitchAllocateTarget  SwitchPhase = "allocate"
	SwitchActivateAndSend SwitchPhase = "activate-send"
)

type SwitchSendStatus string

const (
	SwitchSendAccepted SwitchSendStatus = "accepted"
	SwitchSendRejected SwitchSendStatus = "rejected"
	SwitchSendUnknown  SwitchSendStatus = "unknown"
)

type SwitchRequest struct {
	ChatID             string
	Provider           string
	Model              string
	Options            json.RawMessage
	Cancel             bool
	ExpectedGeneration int64 `json:"expectedGeneration,string,omitempty"`
}

type SwitchTarget struct {
	Chat     Chat
	Provider string
	Model    string
	Options  json.RawMessage
}

// SwitchAttachment is the committed identity. Publishing it requires no
// additional history lookup and must not allocate another logical chat.
type SwitchAttachment struct {
	Chat    Chat
	Session ProviderSession
	Through int64 `json:"through,string"`
}

type SwitchDelivery struct {
	Attachment SwitchAttachment
	Brief      string
	Resource   acp.ContentBlock
}

type SwitchResult struct {
	Phase        SwitchPhase
	Attachment   SwitchAttachment
	Status       SwitchSendStatus
	ExportPath   string
	ExportBytes  int64 `json:"exportBytes,string"`
	ExportSHA256 string
}

// SwitchHost callbacks are operation-local closures retaining the prepared
// native connection. The core never calls them while holding a SQL transaction.
type SwitchHost struct {
	// EndTurn gates new sends, ends or cancels the old turn and drains capture.
	// The returned release keeps sends gated through the remaining steps.
	EndTurn func(context.Context, Chat, bool) (release func(), err error)
	// WriteExport uses the existing streaming Markdown renderer through N.
	// It includes captured incomplete prefixes with interruption annotations.
	WriteExport func(context.Context, Chat, int64, io.Writer) error
	// Allocate starts a provider session without publishing it as active.
	Allocate func(context.Context, SwitchTarget) (ProviderSession, error)
	// Activated publishes an already prepared local runtime. It performs no
	// fallible provider work and receives the committed generation/attachment.
	Activated func(SwitchAttachment)
	// Send classifies known rejection separately from possible submission.
	// An empty or inconsistent status is conservatively unknown.
	Send func(context.Context, SwitchDelivery) (SwitchSendStatus, error)
	// Discard closes only this operation's unactivated prepared runtime.
	// It does not delete a native thread or issue a replacement allocation.
	Discard func(ProviderSession)
	Phase   func(SwitchPhase)
}
