package foundation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"studio/internal/layout"
)

// OfflineImportPlan is a complete, independently captured graph. ID identifies
// one operation; retrying it requires the same ordered records and readers.
// Recipients contain the authoritative joined bus workspace paths, never keys.
type OfflineImportPlan struct {
	ID         string
	CapturedAt time.Time
	Recipients []OfflineRecipient
	Chats      []OfflineChat
	Tombstones []string
}
type OfflineRecipient struct{ ID, WorkspacePath string }

// OfflineMetadataReader opens an exact, repeatable byte stream. ImportOffline
// closes it even when a read fails.
type OfflineMetadataReader func(context.Context) (io.ReadCloser, error)

type OfflineChat struct {
	Chat      Chat
	Recipient string
	// TranscriptWorkspace is source evidence, independent of Chat.Workspace.
	// Empty means the original transcript supplied no workspace.
	TranscriptWorkspace string
	// LegacyMetadata contains the original opaque chat fields. InlineParentCount
	// describes a copied parentHistory prefix when no ancestor IDs exist.
	LegacyMetadata       []byte
	LegacyMetadataReader OfflineMetadataReader `json:"-"`
	InlineParentCount    int64
	Parent               *WorkspaceContinuationLink
	Attachments          []OfflineAttachment
	MessageCount         int64
	// ReadMessages yields one ordered message at a time, in the caller's
	// offline source. It must not call back into the target store.
	ReadMessages func(context.Context, func(OfflineMessage) error) error `json:"-"`
	Recycle      *OfflineRecycle
	Finalized    bool
}
type OfflineAttachment struct {
	Session ProviderSession
	// Zero means order is unknown; positive ordinals are original chronology.
	Order          int64
	NativeMetadata []byte
}
type OfflineMessage struct {
	Seq      int64
	Input    MessageInput
	Complete bool
	Pictures []OfflinePicture
}
type OfflinePicture struct {
	MediaType string
	Reader    io.Reader
}
type OfflineRecycle struct {
	RemovedAt, ExpiresAt time.Time
	Phase                string
	Pins                 []RecyclePin
	PinsKnown            bool
	SourceMetadata       []byte
	SourceMetadataReader OfflineMetadataReader `json:"-"`
}
type OfflineImportResult struct {
	Repeated         bool
	ExpiredAtCapture []string
}

var ErrImportConflict = errors.New("offline import conflicts with existing or supplied identity")
var ErrImportWorkspace = errors.New("offline import has missing or conflicting workspace evidence")
var ErrImportRecyclePhase = errors.New("offline import cannot resume unfinished recycle effects")
var ErrImportRecyclePins = errors.New("offline import requires a complete recycle pin snapshot")

const unknownChatActivity = int64(math.MinInt64)

func formatChatActivity(at int64) string {
	if at == unknownChatActivity {
		return ""
	}
	return time.UnixMicro(at).UTC().Format(time.RFC3339Nano)
}

func importActivity(value string) (int64, error) {
	if value == "" {
		return unknownChatActivity, nil
	}
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || at.UnixMicro() == unknownChatActivity {
		return 0, ErrInvalid
	}
	return at.UnixMicro(), nil
}

const offlineImportSchema = `
CREATE TABLE IF NOT EXISTS offline_import_receipts(id TEXT PRIMARY KEY,digest TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS chat_recipient_all ON chats(COALESCE(NULLIF(recipient,''),id));
CREATE TABLE IF NOT EXISTS imported_recipient_homes(recipient TEXT PRIMARY KEY,workspace TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS imported_chat_evidence(chat_id TEXT PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE,transcript_workspace TEXT NOT NULL,source_updated_at TEXT NOT NULL,legacy_metadata BLOB NOT NULL,inline_parent_count INTEGER NOT NULL CHECK(inline_parent_count>=0),recycle_metadata BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS imported_unavailable_history(chat_id TEXT PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS imported_attachment_metadata(session_id TEXT PRIMARY KEY REFERENCES provider_sessions(id) ON DELETE CASCADE,value BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS imported_chat_source_streams(chat_id TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,kind TEXT NOT NULL CHECK(kind IN ('chat','recycle')),total_bytes INTEGER NOT NULL CHECK(total_bytes>=0),PRIMARY KEY(chat_id,kind));
CREATE TABLE IF NOT EXISTS imported_chat_source_chunks(chat_id TEXT NOT NULL,kind TEXT NOT NULL,start_byte INTEGER NOT NULL CHECK(start_byte>=0),bytes BLOB NOT NULL CHECK(length(bytes)>0 AND length(bytes)<=65536),PRIMARY KEY(chat_id,kind,start_byte),FOREIGN KEY(chat_id,kind) REFERENCES imported_chat_source_streams(chat_id,kind));
`

// ImportedChatEvidence returns the original optional transcript workspace.
// The bool distinguishes an imported chat from an ordinary chat.
func (s *Store) ImportedChatEvidence(ctx context.Context, id string) (workspace string, imported bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT transcript_workspace FROM imported_chat_evidence WHERE chat_id=?`, id).Scan(&workspace)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return workspace, err == nil, err
}

type OfflineChatSource struct {
	HistoryUnavailable                        bool
	TranscriptWorkspace                       string
	UpdatedAt                                 string
	LegacyMetadata, RecycleMetadata           []byte
	InlineParentCount                         int64
	LegacyMetadataBytes, RecycleMetadataBytes int64
}

// ImportedChatSource exposes source facts without interpreting legacy fields.
func (s *Store) ImportedChatSource(ctx context.Context, id string) (out OfflineChatSource, imported bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT e.transcript_workspace,e.source_updated_at,e.legacy_metadata,e.recycle_metadata,e.inline_parent_count,COALESCE(c.total_bytes,length(e.legacy_metadata)),COALESCE(r.total_bytes,length(e.recycle_metadata)),EXISTS(SELECT 1 FROM imported_unavailable_history u WHERE u.chat_id=e.chat_id) FROM imported_chat_evidence e LEFT JOIN imported_chat_source_streams c ON c.chat_id=e.chat_id AND c.kind='chat' LEFT JOIN imported_chat_source_streams r ON r.chat_id=e.chat_id AND r.kind='recycle' WHERE e.chat_id=?`, id).Scan(&out.TranscriptWorkspace, &out.UpdatedAt, &out.LegacyMetadata, &out.RecycleMetadata, &out.InlineParentCount, &out.LegacyMetadataBytes, &out.RecycleMetadataBytes, &out.HistoryUnavailable)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, nil
	}
	return out, err == nil, err
}

// ImportedAttachmentMetadata returns opaque bytes retained separately from options.
func (s *Store) ImportedAttachmentMetadata(ctx context.Context, id string) (value []byte, imported bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT value FROM imported_attachment_metadata WHERE session_id=?`, id).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return value, err == nil, err
}

type validatedImport struct {
	chats  map[string]*OfflineChat
	homes  map[string]string
	chains map[string][]HistorySegment
	result OfflineImportResult
}

// activeNative reports whether the chat's active attachment has a native id.
func activeNative(c *OfflineChat) bool {
	for _, a := range c.Attachments {
		if a.Session.ID == c.Chat.ActiveSessionID && a.Session.NativeID != "" {
			return true
		}
	}
	return false
}

func effectiveImportRecipient(c *OfflineChat) string {
	if c.Recipient != "" {
		return c.Recipient
	}
	return c.Chat.ID
}
func validImportString(s string) bool { return small(s) && utf8.ValidString(s) }
func validImportID(id string) bool {
	return id != "" && validImportString(id) && !strings.ContainsRune(id, 0)
}

func validateOfflineImport(p *OfflineImportPlan) (v validatedImport, err error) {
	v = validatedImport{chats: map[string]*OfflineChat{}, homes: map[string]string{}, chains: map[string][]HistorySegment{}, result: OfflineImportResult{ExpiredAtCapture: []string{}}}
	if !validImportID(p.ID) || !validRecycleTime(p.CapturedAt) || len(p.Chats)+len(p.Tombstones) == 0 {
		return v, ErrInvalid
	}
	for _, r := range p.Recipients {
		if !validImportID(r.ID) || !validImportString(r.WorkspacePath) || !filepath.IsAbs(r.WorkspacePath) {
			return v, ErrImportWorkspace
		}
		if _, ok := v.homes[r.ID]; ok {
			return v, ErrImportConflict
		}
		v.homes[r.ID] = r.WorkspacePath
	}
	sessions := map[string]bool{}
	tombs := map[string]bool{}
	type pinKey struct {
		chat, workspace string
		position        int
	}
	pins := map[pinKey]bool{}
	for _, id := range p.Tombstones {
		if !validImportID(id) || tombs[id] {
			return v, ErrImportConflict
		}
		tombs[id] = true
	}
	for i := range p.Chats {
		c := &p.Chats[i]
		ch := c.Chat
		if !validImportID(ch.ID) || !validImportString(ch.Title) || !validImportString(ch.Workspace) || !filepath.IsAbs(ch.Workspace) || c.Recipient != "" && !validImportID(c.Recipient) || !validImportString(c.TranscriptWorkspace) || ch.Generation < 1 || c.MessageCount < 0 || c.MessageCount == math.MaxInt64 || c.MessageCount > 0 && c.ReadMessages == nil {
			return v, ErrInvalid
		}
		if _, err = importActivity(ch.UpdatedAt); err != nil {
			return v, err
		}
		// Unavailable history is admitted only as an original head with no
		// transcript-derived records or history edge. A retained one is a recycled
		// chat. A live one is a chat that the source lists with its provider and
		// no saved history, and it must have an active provider session with a
		// native id, since that session is all it has.
		if ch.HistoryUnavailable && (c.Recycle == nil && !activeNative(c) || !ch.Head || c.Parent != nil || c.MessageCount != 0 || c.ReadMessages != nil || c.TranscriptWorkspace != "" || len(c.LegacyMetadata) != 0 || c.LegacyMetadataReader != nil) {
			return v, ErrInvalid
		}
		if len(c.LegacyMetadata) > ChunkBytes || c.LegacyMetadata != nil && c.LegacyMetadataReader != nil || c.InlineParentCount < 0 || c.InlineParentCount > c.MessageCount || c.Parent != nil && c.InlineParentCount > 0 {
			return v, ErrInvalid
		}
		if c.TranscriptWorkspace != "" && (!filepath.IsAbs(c.TranscriptWorkspace) || !layout.SamePath(c.TranscriptWorkspace, ch.Workspace)) {
			return v, ErrImportWorkspace
		}
		if v.chats[ch.ID] != nil || tombs[ch.ID] {
			return v, ErrImportConflict
		}
		v.chats[ch.ID] = c
		if c.Finalized && (ch.Head || c.Recycle != nil) {
			return v, ErrImportConflict
		}
		if c.Recycle != nil {
			if c.Recycle.Phase != "retained" {
				return v, ErrImportRecyclePhase
			}
			if !c.Recycle.PinsKnown {
				return v, ErrImportRecyclePins
			}
			if !validRecycleTime(c.Recycle.RemovedAt) || c.Recycle.RemovedAt.After(p.CapturedAt) || !c.Recycle.ExpiresAt.Equal(c.Recycle.RemovedAt.Add(30*24*time.Hour)) || len(c.Recycle.SourceMetadata) > ChunkBytes || c.Recycle.SourceMetadata != nil && c.Recycle.SourceMetadataReader != nil {
				return v, ErrInvalid
			}
			if !c.Recycle.RemovedAt.Add(30 * 24 * time.Hour).After(p.CapturedAt) {
				v.result.ExpiredAtCapture = append(v.result.ExpiredAtCapture, ch.ID)
			}
			for _, pin := range c.Recycle.Pins {
				var identity struct{ Kind, Session string }
				key := pinKey{ch.ID, pin.WorkspaceID, pin.Position}
				if !validImportID(pin.WorkspaceID) || pin.Position < 0 || len(pin.Value) > MetadataBytes || json.Unmarshal(pin.Value, &identity) != nil || identity.Kind != "chat" || identity.Session != ch.ID || pins[key] {
					return v, ErrInvalid
				}
				pins[key] = true
			}
		}
		active := ch.ActiveSessionID == ""
		orders := map[int64]bool{}
		for _, a := range c.Attachments {
			s := a.Session
			if !validImportID(s.ID) || s.ChatID != ch.ID || !validImportString(s.Provider) || !validImportString(s.NativeID) || !validImportString(s.Model) || len(s.Options) > MetadataBytes || len(s.Options) > 0 && !json.Valid(s.Options) || len(a.NativeMetadata) > ChunkBytes || a.Order < 0 {
				return v, ErrInvalid
			}
			if sessions[s.ID] || a.Order > 0 && orders[a.Order] {
				return v, ErrImportConflict
			}
			sessions[s.ID] = true
			if a.Order > 0 {
				orders[a.Order] = true
			}
			if s.ID == ch.ActiveSessionID {
				if ch.Provider != "" && ch.Provider != s.Provider || ch.Model != "" && ch.Model != s.Model {
					return v, ErrImportConflict
				}
				active = true
			}
		}
		if !active || ch.ActiveSessionID == "" && (ch.Provider != "" || ch.Model != "") {
			return v, ErrInvalid
		}
	}
	ownerRoots := map[string]string{}
	head := map[string]bool{}
	retained := map[string]bool{}
	usedHomes := map[string]bool{}
	openStages, retiredStages := map[string]bool{}, map[string]bool{}
	for _, c := range p.Chats {
		segment := &c
		seen := map[string]bool{c.Chat.ID: true}
		reverse := []HistorySegment{}
		for segment.Parent != nil {
			edge := segment.Parent
			source := v.chats[edge.Source]
			if edge.Destination != segment.Chat.ID || source == nil || source.Chat.HistoryUnavailable || seen[edge.Source] || len(reverse) >= 99 || edge.Through < 0 || edge.Through > source.MessageCount || effectiveImportRecipient(source) != effectiveImportRecipient(&c) {
				return v, ErrImportConflict
			}
			seen[edge.Source] = true
			reverse = append(reverse, HistorySegment{ChatID: edge.Source, Through: edge.Through})
			segment = source
		}
		recipient := effectiveImportRecipient(&c)
		if c.Recycle != nil || c.Finalized {
			retiredStages[recipient] = true
		} else {
			openStages[recipient] = true
		}
		root := segment.Chat.ID
		if existing := ownerRoots[recipient]; existing != "" && existing != root {
			return v, ErrImportConflict
		}
		ownerRoots[recipient] = root
		if c.Chat.Head {
			if head[recipient] {
				return v, ErrImportConflict
			}
			head[recipient] = true
		}
		if home, ok := v.homes[recipient]; ok {
			usedHomes[recipient] = true
			if segment.TranscriptWorkspace != "" && !layout.SamePath(home, segment.TranscriptWorkspace) {
				return v, ErrImportWorkspace
			}
		} else if segment.Recipient != "" || c.Recipient != "" && c.Recipient != segment.Chat.ID {
			return v, ErrImportWorkspace
		}
		for i := len(reverse) - 1; i >= 0; i-- {
			v.chains[c.Chat.ID] = append(v.chains[c.Chat.ID], reverse[i])
			if !c.Finalized {
				retained[reverse[i].ChatID] = true
			}
		}
	}
	for _, c := range p.Chats {
		if c.Finalized && !retained[c.Chat.ID] {
			return v, ErrImportConflict
		}
	}
	for recipient := range openStages {
		if !head[recipient] && !retiredStages[recipient] {
			return v, ErrImportConflict
		}
	}
	// Chat IDs and recipient addresses occupy different columns but share the
	// registration namespace. A chain may use its own root ID as its address.
	for recipient, root := range ownerRoots {
		if tombs[recipient] || v.chats[recipient] != nil && recipient != root {
			return v, ErrImportConflict
		}
	}
	if len(usedHomes) != len(v.homes) {
		return v, ErrImportConflict
	}
	return v, nil
}
