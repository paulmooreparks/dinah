package templateprep

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"studio/internal/resource/localfs"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

// fileItemID is a file or folder's template item ID, worked out from its
// relative path and kind alone. A starter's item IDs must be kept across its
// revisions, and the path is already in the package, so every inventory of
// the same folder, in any run of the program, gives the same ID.
func fileItemID(relativePath string, directory bool) string {
	kind := "file"
	if directory {
		kind = "folder"
	}
	sum := sha256.Sum256([]byte(kind + "\x00" + relativePath))
	return kind + "_" + hex.EncodeToString(sum[:16])
}

type SourceCandidate struct {
	Key    string
	Source workspaces.TemplateSource
}
type TeamCandidate struct {
	Key, Title string
	Team       workspaces.TemplateTeam
	Findings   []TemplateInventoryFinding
	// SettingsFrom says, by role item ID, where each resolved role's settings
	// came from (SettingsFromChat or SettingsFromSource).
	SettingsFrom map[string]string
}

// Observation comes only from trusted composition. Mapping and candidate keys
// are private registry identities and never enter a portable declaration.
type Observation struct {
	Mapping, MetadataRevision string
	Folder                    *localfs.Folder
	Sources                   []SourceCandidate
	Teams                     []TeamCandidate
	Findings                  []TemplateInventoryFinding
}

type inventoryState struct {
	View                 TemplateInventory
	Mapping, Metadata    string
	SourceKeys, TeamKeys map[string]string
	TeamBodies           map[string]workspaces.TemplateTeam
	TeamFindings         map[string][]TemplateInventoryFinding
	// Previous is what the inventory keeps of the revision being replaced,
	// or nil when none was given.
	Previous *PreviousItems
	Charge   int64 `json:"-"`
	Reads    int   `json:"-"`
}

type Service struct {
	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
	observe       func(context.Context, string) (Observation, error)
	inventories   map[string]*inventoryState
	busy          map[string]bool
	secret        string
	closed        bool
	active        int
	joined        chan struct{}
	metadataBytes int64
	consumers     map[string]*consumer
	grants        map[string]*readGrant
	sessions      map[string]*readSession
	now           func() time.Time
}

func NewService(parent context.Context, observe func(context.Context, string) (Observation, error)) *Service {
	ctx, cancel := context.WithCancel(parent)
	return &Service{ctx: ctx, cancel: cancel, observe: observe, inventories: map[string]*inventoryState{}, busy: map[string]bool{}, secret: rand.Text(), joined: make(chan struct{}), consumers: map[string]*consumer{}, grants: map[string]*readGrant{}, sessions: map[string]*readSession{}, now: time.Now}
}

func problem(code, reason string) error { return &workspaceops.Problem{Code: code, Reason: reason} }

func (s *Service) enter(caller context.Context) (context.Context, func(), error) {
	s.mu.Lock()
	if s.closed || s.ctx.Err() != nil {
		s.mu.Unlock()
		return nil, nil, workspaceops.ErrNotAuthorized
	}
	if err := caller.Err(); err != nil {
		s.mu.Unlock()
		return nil, nil, err
	}
	if s.active >= 4 {
		s.mu.Unlock()
		return nil, nil, problem("busy", "Four preparation calls are active. Retry after one finishes.")
	}
	s.active++
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(s.ctx)
	stop := context.AfterFunc(caller, cancel)
	return ctx, func() {
		stop()
		cancel()
		s.mu.Lock()
		s.active--
		if s.closed && s.active == 0 {
			close(s.joined)
		}
		s.mu.Unlock()
	}, nil
}

func (s *Service) CloseAdmission() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.cancel()
		if s.active == 0 {
			close(s.joined)
		}
	}
	s.mu.Unlock()
}

func (s *Service) Shutdown(ctx context.Context) error {
	s.CloseAdmission()
	select {
	case <-s.joined:
		s.mu.Lock()
		s.inventories = map[string]*inventoryState{}
		s.busy = map[string]bool{}
		s.metadataBytes = 0
		s.grants = map[string]*readGrant{}
		s.sessions = map[string]*readSession{}
		s.mu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) Inventory(caller context.Context, in TemplateInventoryRequest) (TemplateInventory, error) {
	ctx, leave, err := s.enter(caller)
	if err != nil {
		return TemplateInventory{}, err
	}
	defer leave()
	if in.WorkspaceID == "" || in.PageSize < 0 || in.PageSize > 200 || len(in.PrepareFiles) > 200 || len(in.SourceHandles) > 2000 {
		return TemplateInventory{}, problem("invalid_request", "The inventory request exceeds its limits or has no workspace.")
	}
	if in.InventoryID == "" && (in.Freshness != "" || len(in.PrepareFiles) > 0 || len(in.SourceHandles) > 0 || in.LeadHandle != "") {
		return TemplateInventory{}, problem("stale_inventory", "Start with an inventory of the explicit workspace.")
	}
	var previous *PreviousItems
	if in.TemplateID != "" || len(in.PreviousPackage) > 0 {
		if in.InventoryID != "" {
			return TemplateInventory{}, problem("previous_package_fixed", "The previous package is given when an inventory starts. Start a new inventory to use another.")
		}
		if in.TemplateID == "" || len(in.PreviousPackage) == 0 {
			return TemplateInventory{}, problem("invalid_request", "Give the starter's ID and the previous package together.")
		}
		if previous, err = readPrevious(in.TemplateID, in.PreviousPackage); err != nil {
			return TemplateInventory{}, err
		}
	}
	s.mu.Lock()
	id := in.InventoryID
	old := s.inventories[id]
	creating := id == ""
	if creating {
		if len(s.inventories) >= 8 {
			s.mu.Unlock()
			return TemplateInventory{}, problem("busy", "Eight inventories are retained. Release an inventory before creating another.")
		}
		id = rand.Text()
		s.inventories[id] = nil
	} else if old == nil || old.View.WorkspaceID != in.WorkspaceID {
		s.mu.Unlock()
		return TemplateInventory{}, problem("stale_inventory", "The inventory does not belong to this workspace. Refresh it.")
	}
	if s.busy[id] || (old != nil && old.Reads > 0) {
		s.mu.Unlock()
		return TemplateInventory{}, problem("busy", "The inventory is being updated. Retry after it finishes.")
	}
	s.busy[id] = true
	s.mu.Unlock()
	committed := false
	defer func() {
		s.mu.Lock()
		delete(s.busy, id)
		if creating && !committed {
			delete(s.inventories, id)
		}
		s.mu.Unlock()
	}()
	if s.observe == nil {
		return TemplateInventory{}, problem("workspace_unavailable", "Workspace preparation is unavailable.")
	}
	observation, err := s.observe(ctx, in.WorkspaceID)
	if err != nil {
		if ctx.Err() != nil {
			return TemplateInventory{}, ctx.Err()
		}
		return TemplateInventory{}, problem("workspace_unavailable", "The selected workspace is unavailable.")
	}
	if len(observation.Sources) > 2000 || len(observation.Teams) > 2000 {
		return TemplateInventory{}, problem("limit_exceeded", "Workspace candidate metadata exceeds the inventory limits.")
	}
	st := &inventoryState{View: TemplateInventory{Version: 1, InventoryID: id, WorkspaceID: in.WorkspaceID, Freshness: rand.Text(), Sources: []TemplateInventorySource{}, Teams: []TemplateInventoryTeam{}, Files: []TemplateInventoryFile{}, PreparedFiles: []TemplateInventoryFile{}, Findings: []TemplateInventoryFinding{}}, Mapping: observation.Mapping, Metadata: observation.MetadataRevision, SourceKeys: map[string]string{}, TeamKeys: map[string]string{}, TeamBodies: map[string]workspaces.TemplateTeam{}}
	if old != nil {
		data, _ := json.Marshal(old)
		if err = json.Unmarshal(data, st); err != nil {
			return TemplateInventory{}, err
		}
		st.View.PreparedFiles = []TemplateInventoryFile{}
		st.View.Findings = []TemplateInventoryFinding{}
	} else {
		st.Previous = previous
	}
	st.View.Findings = append(st.View.Findings, observation.Findings...)
	stale := old != nil && (old.Mapping != observation.Mapping || old.Metadata != observation.MetadataRevision || in.Freshness != old.View.Freshness)
	mappingChanged := old == nil || old.Mapping != observation.Mapping
	if stale {
		st.View.Findings = append(st.View.Findings, TemplateInventoryFinding{Code: "stale_inventory", Reason: "The workspace or selection changed. Use this refreshed inventory."})
		st.View.Freshness = rand.Text()
	}
	if old == nil || old.Metadata != observation.MetadataRevision || mappingChanged {
		st.View.Sources = []TemplateInventorySource{}
		st.View.Teams = []TemplateInventoryTeam{}
		st.View.Team = nil
		st.SourceKeys = map[string]string{}
		st.TeamKeys = map[string]string{}
		st.TeamBodies = map[string]workspaces.TemplateTeam{}
		st.TeamFindings = map[string][]TemplateInventoryFinding{}
		for _, candidate := range observation.Sources {
			handle := rand.Text()
			st.SourceKeys[handle] = candidate.Key
			st.View.Sources = append(st.View.Sources, TemplateInventorySource{Handle: handle, Source: candidate.Source})
		}
		st.Previous.sources(st.View.Sources)
		for _, candidate := range observation.Teams {
			handle := rand.Text()
			st.TeamKeys[handle] = candidate.Key
			if len(candidate.Findings) == 0 {
				st.TeamBodies[handle] = st.Previous.team(candidate.Team)
			} else {
				for _, finding := range candidate.Findings {
					finding.ItemID = handle
					st.TeamFindings[handle] = append(st.TeamFindings[handle], finding)
				}
			}
			st.View.Teams = append(st.View.Teams, TemplateInventoryTeam{Handle: handle, Title: candidate.Title})
		}
	}
	for _, team := range st.View.Teams {
		st.View.Findings = append(st.View.Findings, st.TeamFindings[team.Handle]...)
	}
	st.Mapping, st.Metadata = observation.Mapping, observation.MetadataRevision
	rows := []TemplateInventoryFile{}
	truncated := false
	if observation.Folder == nil {
		st.View.Findings = append(st.View.Findings, TemplateInventoryFinding{Code: "folder_unavailable", Reason: "The primary local folder is unavailable."})
	} else {
		rows, truncated, err = listCandidates(ctx, *observation.Folder)
		if err != nil {
			if ctx.Err() != nil {
				return TemplateInventory{}, ctx.Err()
			}
			return TemplateInventory{}, problem("folder_unavailable", "The primary local folder could not be listed.")
		}
	}
	prior := map[string]TemplateInventoryFile{}
	if !mappingChanged {
		for _, row := range st.View.Files {
			prior[row.RelativePath] = row
		}
	}
	for n := range rows {
		row := &rows[n]
		was, ok := prior[row.RelativePath]
		if ok && was.Directory == row.Directory {
			row.Handle, row.ItemID = was.Handle, was.ItemID
			row.Prepared, row.Revision = was.Prepared, was.Revision
		} else {
			row.Handle = rand.Text()
			row.ItemID = fileItemID(row.RelativePath, row.Directory)
			if id, ok := st.Previous.fileID(row.RelativePath, row.Directory); ok {
				row.ItemID = id
			}
		}
	}
	revision := folderRevision(observation.Mapping, rows, truncated)
	listingChanged := old == nil || revision != old.View.FolderRevision
	st.View.Files, st.View.FolderRevision, st.View.Truncated = rows, revision, truncated
	selectionUpdate := in.SourceHandles != nil || in.LeadHandle != ""
	if !stale && selectionUpdate {
		selected := map[string]bool{}
		if in.SourceHandles != nil {
			for _, handle := range in.SourceHandles {
				if _, ok := st.SourceKeys[handle]; !ok || selected[handle] {
					return TemplateInventory{}, problem("stale_inventory", "A source selection is invalid. Refresh the inventory.")
				}
				selected[handle] = true
			}
		} else {
			for _, row := range st.View.Sources {
				selected[row.Handle] = row.Selected
			}
		}
		lead := in.LeadHandle
		if lead != "" {
			if findings := st.TeamFindings[lead]; len(findings) > 0 {
				return TemplateInventory{}, problem(findings[0].Code, findings[0].Reason)
			}
			if _, ok := st.TeamBodies[lead]; !ok {
				return TemplateInventory{}, problem("stale_inventory", "The selected lead is unavailable. Refresh the inventory.")
			}
		}
		changed := false
		for n := range st.View.Sources {
			row := &st.View.Sources[n]
			if row.Selected != selected[row.Handle] {
				changed = true
			}
			row.Selected = selected[row.Handle]
		}
		for n := range st.View.Teams {
			row := &st.View.Teams[n]
			if row.Selected != (row.Handle == lead) {
				changed = true
			}
			row.Selected = row.Handle == lead
		}
		st.View.Team = nil
		if lead != "" {
			body := st.TeamBodies[lead]
			st.View.Team = &body
		}
		if changed {
			st.View.Freshness = rand.Text()
		}
	}
	preparing := len(in.PrepareFiles) > 0
	if preparing && !stale {
		if observation.Folder == nil {
			return TemplateInventory{}, problem("folder_unavailable", "The primary local folder is unavailable.")
		}
		selectedRows := []TemplateInventoryFile{}
		indices := map[string]int{}
		for n, row := range rows {
			indices[row.Handle] = n
		}
		for _, handle := range in.PrepareFiles {
			n, ok := indices[handle]
			if !ok {
				return TemplateInventory{}, problem("path_refused", "A selected file handle is unavailable. Refresh the inventory.")
			}
			selectedRows = append(selectedRows, rows[n])
		}
		verify := func(ctx context.Context) error {
			current, err := s.observe(ctx, in.WorkspaceID)
			if err != nil {
				return err
			}
			if current.Mapping != observation.Mapping || current.MetadataRevision != observation.MetadataRevision {
				return problem("stale_inventory", "The workspace mapping changed.")
			}
			return nil
		}
		files, findings, readErr := readBatch(ctx, *observation.Folder, selectedRows, verify)
		if readErr != nil {
			return TemplateInventory{}, readErr
		}
		if len(findings) > 0 {
			for _, finding := range findings {
				if finding.Code == "stale_inventory" {
					return TemplateInventory{}, problem("stale_inventory", finding.Reason)
				}
				if finding.Code == "file_missing" {
					kept := rows[:0]
					for _, row := range rows {
						if row.ItemID != finding.ItemID {
							kept = append(kept, row)
						}
					}
					rows = kept
					st.View.Freshness = rand.Text()
					listingChanged = true
				}
				if finding.Code == "file_changed" {
					for n := range rows {
						if rows[n].ItemID == finding.ItemID {
							rows[n].Prepared = false
							rows[n].Revision = ""
							rows[n].Handle = rand.Text()
							st.View.Freshness = rand.Text()
							listingChanged = true
						}
					}
				}
			}
			st.View.Findings = append(st.View.Findings, findings...)
		} else {
			for n, file := range files {
				index := indices[selectedRows[n].Handle]
				row := &rows[index]
				if !row.Prepared || row.Revision != file.SHA256 {
					st.View.Freshness = rand.Text()
				}
				row.Prepared = true
				row.Revision = file.SHA256
				row.Size = file.Size
				st.View.PreparedFiles = append(st.View.PreparedFiles, *row)
			}
		}
		st.View.Files = rows
		updatedRevision := folderRevision(observation.Mapping, rows, truncated)
		if updatedRevision != revision {
			listingChanged = true
			revision = updatedRevision
			st.View.FolderRevision = revision
		}
	}
	if err = ctx.Err(); err != nil {
		return TemplateInventory{}, err
	}
	chargeBytes, err := json.Marshal(st)
	if err != nil {
		return TemplateInventory{}, problem("invalid_inventory", "Workspace metadata could not be represented.")
	}
	var owned inventoryState
	if err = json.Unmarshal(chargeBytes, &owned); err != nil {
		return TemplateInventory{}, err
	}
	st = &owned
	st.Charge = int64(len(chargeBytes))
	s.mu.Lock()
	oldCharge := int64(0)
	if old != nil {
		oldCharge = old.Charge
	}
	if s.closed {
		s.mu.Unlock()
		return TemplateInventory{}, workspaceops.ErrNotAuthorized
	}
	if st.Charge > 16<<20-(s.metadataBytes-oldCharge) {
		s.mu.Unlock()
		return TemplateInventory{}, problem("limit_exceeded", "Retained inventory metadata exceeds 16 MiB.")
	}
	s.metadataBytes += st.Charge - oldCharge
	s.inventories[id] = st
	s.retireSupersededLocked(id, st.View.Freshness)
	committed = true
	s.mu.Unlock()
	result := st.View
	result.ListingIncluded = true
	if (selectionUpdate || preparing) && in.FolderCursor == "" && in.PageSize == 0 && !listingChanged && !stale {
		result.ListingIncluded = false
		result.Files = []TemplateInventoryFile{}
		result.NextCursor = ""
		data, _ := json.Marshal(result)
		var detached TemplateInventory
		err = json.Unmarshal(data, &detached)
		return detached, err
	}
	start := 0
	if in.FolderCursor != "" {
		offset, code := s.cursorOffset(in.FolderCursor, id, revision)
		if code != "" {
			result.Findings = append(result.Findings, TemplateInventoryFinding{Code: code, Reason: "The folder cursor is invalid or stale. Replace the listing with this first page."})
		} else if offset <= len(rows) {
			start = offset
		} else {
			result.Findings = append(result.Findings, TemplateInventoryFinding{Code: "folder_cursor_invalid", Reason: "Replace the listing with this first page."})
		}
	}
	pageSize := in.PageSize
	if pageSize == 0 {
		pageSize = 200
	}
	end := min(start+pageSize, len(rows))
	result.Files = rows[start:end]
	result.NextCursor = ""
	if end < len(rows) {
		result.NextCursor = s.cursor(id, revision, end)
	}
	data, _ := json.Marshal(result)
	var detached TemplateInventory
	err = json.Unmarshal(data, &detached)
	return detached, err
}

func folderRevision(mapping string, rows []TemplateInventoryFile, truncated bool) string {
	identityRows := append([]TemplateInventoryFile(nil), rows...)
	for n := range identityRows {
		identityRows[n].Prepared = false
		identityRows[n].Revision = ""
		identityRows[n].Handle = ""
		identityRows[n].ItemID = ""
	}
	data, _ := json.Marshal(struct {
		Mapping   string
		Rows      []TemplateInventoryFile
		Truncated bool
	}{mapping, identityRows, truncated})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Service) cursor(id, revision string, offset int) string {
	body := id + "|" + revision + "|" + strconv.Itoa(offset)
	mac := hmac.New(sha256.New, []byte(s.secret))
	_, _ = mac.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString([]byte(body)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Service) cursorOffset(token, id, revision string) (int, string) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return 0, "folder_cursor_invalid"
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return 0, "folder_cursor_invalid"
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, "folder_cursor_invalid"
	}
	mac := hmac.New(sha256.New, []byte(s.secret))
	_, _ = mac.Write(body)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return 0, "folder_cursor_invalid"
	}
	fields := strings.Split(string(body), "|")
	if len(fields) != 3 || fields[0] != id {
		return 0, "folder_cursor_invalid"
	}
	if fields[1] != revision {
		return 0, "folder_cursor_stale"
	}
	offset, err := strconv.Atoi(fields[2])
	if err != nil || offset < 0 {
		return 0, "folder_cursor_invalid"
	}
	return offset, ""
}
