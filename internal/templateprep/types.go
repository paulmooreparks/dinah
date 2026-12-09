// Package templateprep owns bounded, read-only template preparation state.
package templateprep

import (
	"context"
	"studio/internal/workspaces"
)

type TemplateInventoryRequest struct {
	WorkspaceID   string   `json:"workspaceId"`
	InventoryID   string   `json:"inventoryId,omitempty"`
	Freshness     string   `json:"freshness,omitempty"`
	SourceHandles []string `json:"sourceHandles,omitempty"`
	LeadHandle    string   `json:"leadHandle,omitempty"`
	FolderCursor  string   `json:"folderCursor,omitempty"`
	PageSize      int      `json:"pageSize,omitempty"`
	PrepareFiles  []string `json:"prepareFiles,omitempty"`
	// TemplateID and PreviousPackage are given together on the call that
	// starts an inventory: the starter's ID and the package of the revision
	// being replaced, whose item IDs the inventory keeps where items match.
	TemplateID      string `json:"templateId,omitempty"`
	PreviousPackage []byte `json:"previousPackage,omitempty"`
}

type TemplateInventory struct {
	Version         int                        `json:"version"`
	InventoryID     string                     `json:"inventoryId"`
	WorkspaceID     string                     `json:"workspaceId"`
	Freshness       string                     `json:"freshness"`
	Sources         []TemplateInventorySource  `json:"sources"`
	Teams           []TemplateInventoryTeam    `json:"teams"`
	Team            *workspaces.TemplateTeam   `json:"team,omitempty"`
	Files           []TemplateInventoryFile    `json:"files"`
	ListingIncluded bool                       `json:"listingIncluded"`
	FolderRevision  string                     `json:"folderRevision"`
	PreparedFiles   []TemplateInventoryFile    `json:"preparedFiles"`
	NextCursor      string                     `json:"nextCursor,omitempty"`
	Truncated       bool                       `json:"truncated"`
	Findings        []TemplateInventoryFinding `json:"findings"`
}

type TemplateInventorySource struct {
	Handle   string                    `json:"handle"`
	Selected bool                      `json:"selected"`
	Source   workspaces.TemplateSource `json:"source"`
}

type TemplateInventoryTeam struct {
	Handle   string `json:"handle"`
	Title    string `json:"title"`
	Selected bool   `json:"selected"`
}

type TemplateInventoryFile struct {
	Handle       string `json:"handle"`
	ItemID       string `json:"itemId"`
	RelativePath string `json:"relativePath"`
	Directory    bool   `json:"directory"`
	Size         int64  `json:"size"`
	ModifiedAt   string `json:"modifiedAt,omitempty"`
	Selectable   bool   `json:"selectable"`
	// Reason says in a sentence why a file is not offered; it is empty for a
	// selectable file and for a folder.
	Reason   string `json:"reason,omitempty"`
	Prepared bool   `json:"prepared"`
	Revision string `json:"revision,omitempty"`
}

type TemplateInventoryFinding struct {
	ItemID string `json:"itemId,omitempty"`
	// Title is the stored title of the role a finding is about, so a page can
	// say which role it means; it is empty for other findings.
	Title  string `json:"title,omitempty"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

type ReadWorkspaceTemplateFilesRequest struct {
	WorkspaceID string   `json:"workspaceId"`
	InventoryID string   `json:"inventoryId"`
	Freshness   string   `json:"freshness"`
	FileHandles []string `json:"fileHandles"`
}

type ReadWorkspaceTemplateFilesResult struct {
	InventoryID string                     `json:"inventoryId"`
	Freshness   string                     `json:"freshness"`
	Files       []WorkspaceTemplateBytes   `json:"files"`
	Findings    []TemplateInventoryFinding `json:"findings"`
}

type WorkspaceTemplateBytes struct {
	ItemID       string `json:"itemId"`
	RelativePath string `json:"relativePath"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	Data         []byte `json:"data"`
}

type ConfirmWorkspaceTemplateFileReadRequest struct {
	Consumer    string   `json:"consumer"`
	WorkspaceID string   `json:"workspaceId"`
	InventoryID string   `json:"inventoryId"`
	Freshness   string   `json:"freshness"`
	FileHandles []string `json:"fileHandles"`
}

type WorkspaceTemplateFileReadGrant struct {
	Grant         string `json:"grant"`
	InventoryID   string `json:"inventoryId"`
	Freshness     string `json:"freshness"`
	RedeemBy      string `json:"redeemBy"`
	SelectedCount int    `json:"selectedCount"`
}

type BeginWorkspaceTemplateFileReadRequest struct {
	Grant       string `json:"grant"`
	WorkspaceID string `json:"workspaceId"`
	InventoryID string `json:"inventoryId"`
	Freshness   string `json:"freshness"`
}

type WorkspaceTemplateFileReadSession struct {
	Session     string `json:"session"`
	InventoryID string `json:"inventoryId"`
	Freshness   string `json:"freshness"`
	ReadBy      string `json:"readBy"`
	Remaining   int    `json:"remaining"`
}

type TemplatePreparationFiles interface {
	BeginWorkspaceTemplateFileRead(
		ctx context.Context,
		request BeginWorkspaceTemplateFileReadRequest,
	) (WorkspaceTemplateFileReadSession, error)

	ReadWorkspaceTemplateFiles(
		ctx context.Context,
		session string,
		request ReadWorkspaceTemplateFilesRequest,
	) (ReadWorkspaceTemplateFilesResult, error)
}
