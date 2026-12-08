package templateprep

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

type consumer struct {
	name   string
	ctx    context.Context
	cancel context.CancelFunc
	closed bool
	active int
	joined chan struct{}
}
type readGrant struct {
	owner                           *consumer
	workspace, inventory, freshness string
	handles                         []string
	deadline                        time.Time
	used                            bool
}
type readSession struct {
	owner                           *consumer
	workspace, inventory, freshness string
	states                          map[string]string
	deadline                        time.Time
}
type preparationFiles struct {
	service *Service
	owner   *consumer
}

func (s *Service) RegisterConsumer(name string) (TemplatePreparationFiles, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctx.Err() != nil {
		return nil, workspaceops.ErrNotAuthorized
	}
	if name == "" || len(name) > 256 || len(s.consumers) >= 128 || s.consumers[name] != nil {
		return nil, problem("invalid_registration", "The preparation registration is invalid, repeated or exceeds the host limit.")
	}
	ctx, cancel := context.WithCancel(s.ctx)
	c := &consumer{name: name, ctx: ctx, cancel: cancel, joined: make(chan struct{})}
	s.consumers[name] = c
	return preparationFiles{service: s, owner: c}, nil
}

// CloseConsumerAdmission revokes authority and cancels calls without waiting.
// Trusted composition closes all owners before joining any of them.
func (s *Service) CloseConsumerAdmission(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.consumers[name]
	if c == nil {
		return
	}
	if !c.closed {
		c.closed = true
		c.cancel()
		if c.active == 0 {
			close(c.joined)
		}
	}
	for token, g := range s.grants {
		if g.owner == c {
			delete(s.grants, token)
		}
	}
	for token, r := range s.sessions {
		if r.owner == c {
			delete(s.sessions, token)
		}
	}
}

func (s *Service) CloseConsumer(ctx context.Context, name string) error {
	s.CloseConsumerAdmission(name)
	s.mu.Lock()
	c := s.consumers[name]
	s.mu.Unlock()
	if c == nil {
		return workspaceops.ErrNotAuthorized
	}
	select {
	case <-c.joined:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) enterConsumer(caller context.Context, c *consumer) (context.Context, func(), error) {
	ctx, leave, err := s.enter(caller)
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	if c == nil || c.closed || s.consumers[c.name] != c {
		s.mu.Unlock()
		leave()
		return nil, nil, workspaceops.ErrNotAuthorized
	}
	c.active++
	s.mu.Unlock()
	bound, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel)
	return bound, func() {
		stop()
		cancel()
		s.mu.Lock()
		c.active--
		if c.closed && c.active == 0 {
			close(c.joined)
		}
		s.mu.Unlock()
		leave()
	}, nil
}

func (s *Service) expireLocked() {
	now := s.now()
	for key, g := range s.grants {
		if !now.Before(g.deadline) {
			delete(s.grants, key)
		}
	}
	for key, r := range s.sessions {
		if !now.Before(r.deadline) {
			delete(s.sessions, key)
		}
	}
}

// Retire superseded authority on publication, so unusable entries cannot
// exhaust host admission while waiting for their original expiry.
func (s *Service) retireSupersededLocked(inventory, freshness string) {
	for token, g := range s.grants {
		if g.inventory == inventory && g.freshness != freshness {
			delete(s.grants, token)
		}
	}
	for token, r := range s.sessions {
		if r.inventory == inventory && r.freshness != freshness {
			delete(s.sessions, token)
		}
	}
}

// Bookkeeping uses a conservative deterministic content charge. It is separate
// from the inventory charge and does not claim to measure the Go heap.
func (s *Service) bookkeepingLocked() int64 {
	var total int64
	for name := range s.consumers {
		total += int64(len(name) + 256)
	}
	for key, g := range s.grants {
		total += int64(256 + len(key) + len(g.owner.name) + len(g.workspace) + len(g.inventory) + len(g.freshness))
		for _, h := range g.handles {
			total += int64(len(h) + 32)
		}
	}
	for key, r := range s.sessions {
		total += int64(256 + len(key) + len(r.owner.name) + len(r.workspace) + len(r.inventory) + len(r.freshness))
		for h, state := range r.states {
			total += int64(len(h) + len(state) + 32)
		}
	}
	return total
}

func (s *Service) inventoryLocked(workspace, id, freshness string) (*inventoryState, error) {
	inv := s.inventories[id]
	if inv == nil || inv.View.WorkspaceID != workspace || inv.View.Freshness != freshness {
		return nil, problem("stale_inventory", "Refresh the inventory and confirm the current selection.")
	}
	return inv, nil
}

func preparedRows(inv *inventoryState, handles []string) ([]TemplateInventoryFile, error) {
	if len(handles) == 0 || len(handles) > maxCandidates {
		return nil, problem("limit_exceeded", "Select between one and 10000 prepared files.")
	}
	index := map[string]TemplateInventoryFile{}
	for _, row := range inv.View.Files {
		index[row.Handle] = row
	}
	seen := map[string]bool{}
	rows := make([]TemplateInventoryFile, 0, len(handles))
	var total int64
	for _, handle := range handles {
		row, ok := index[handle]
		if !ok || seen[handle] {
			return nil, problem("not_authorized", "The selected handles are invalid or repeated.")
		}
		seen[handle] = true
		if !row.Prepared || row.Directory || !row.Selectable {
			return nil, problem("file_not_prepared", "Prepare each selected stock file before confirmation.")
		}
		if row.Size < 0 || row.Size > workspaces.MaxTemplateContentsBytes-total {
			return nil, problem("limit_exceeded", "The confirmed stock files exceed the template content limit.")
		}
		total += row.Size
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *Service) observeBoundInventory(ctx context.Context, inv *inventoryState) (Observation, error) {
	observation, err := s.observe(ctx, inv.View.WorkspaceID)
	if err != nil || observation.Folder == nil || observation.Mapping != inv.Mapping || observation.MetadataRevision != inv.Metadata {
		// Cancellation alone does not establish that the source changed.
		if ctx.Err() != nil {
			return Observation{}, ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return Observation{}, err
		}
		s.mu.Lock()
		if s.inventories[inv.View.InventoryID] == inv {
			inv.View.Freshness = rand.Text()
			s.retireSupersededLocked(inv.View.InventoryID, inv.View.Freshness)
		}
		s.mu.Unlock()
		return Observation{}, problem("stale_inventory", "The workspace mapping changed or is unavailable. Refresh and confirm again.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.inventories[inv.View.InventoryID] != inv {
		return Observation{}, workspaceops.ErrNotAuthorized
	}
	if err := ctx.Err(); err != nil {
		return Observation{}, err
	}
	return observation, nil
}

func (s *Service) verifyInventory(ctx context.Context, inv *inventoryState) error {
	_, err := s.observeBoundInventory(ctx, inv)
	return err
}

// ConfirmForRegistration is held only by trusted composition, never by the
// injected read port. The registration is a selector for an existing record.
func (s *Service) ConfirmForRegistration(caller context.Context, registration string, in ConfirmWorkspaceTemplateFileReadRequest) (WorkspaceTemplateFileReadGrant, error) {
	s.mu.Lock()
	c := s.consumers[registration]
	s.mu.Unlock()
	if c == nil || registration != in.Consumer {
		return WorkspaceTemplateFileReadGrant{}, workspaceops.ErrNotAuthorized
	}
	ctx, leave, err := s.enterConsumer(caller, c)
	if err != nil {
		return WorkspaceTemplateFileReadGrant{}, err
	}
	defer leave()
	s.mu.Lock()
	s.expireLocked()
	inv, err := s.inventoryLocked(in.WorkspaceID, in.InventoryID, in.Freshness)
	if err != nil {
		s.mu.Unlock()
		return WorkspaceTemplateFileReadGrant{}, err
	}
	if s.busy[in.InventoryID] || inv.Reads > 0 {
		s.mu.Unlock()
		return WorkspaceTemplateFileReadGrant{}, problem("busy", "The inventory has active work. Retry after it finishes.")
	}
	rows, err := preparedRows(inv, in.FileHandles)
	if err != nil {
		s.mu.Unlock()
		return WorkspaceTemplateFileReadGrant{}, err
	}
	s.busy[in.InventoryID] = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.busy, in.InventoryID); s.mu.Unlock() }()
	observation, err := s.observeBoundInventory(ctx, inv)
	if err != nil || observation.Folder == nil {
		if ctx.Err() != nil {
			return WorkspaceTemplateFileReadGrant{}, ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return WorkspaceTemplateFileReadGrant{}, err
		}
		return WorkspaceTemplateFileReadGrant{}, problem("stale_inventory", "The primary folder is unavailable. Refresh the inventory.")
	}
	verify := func(ctx context.Context) error { return s.verifyInventory(ctx, inv) }
	for start := 0; start < len(rows); {
		end := start
		var bytes int64
		for end < len(rows) && end-start < maxBatchFiles && rows[end].Size <= maxBatchBytes-bytes {
			bytes += rows[end].Size
			end++
		}
		if end == start {
			return WorkspaceTemplateFileReadGrant{}, problem("limit_exceeded", "A selected file exceeds the read batch limit.")
		}
		_, findings, readErr := readBatch(ctx, *observation.Folder, rows[start:end], verify)
		if readErr != nil {
			return WorkspaceTemplateFileReadGrant{}, readErr
		}
		if len(findings) > 0 {
			return WorkspaceTemplateFileReadGrant{}, problem(findings[0].Code, findings[0].Reason)
		}
		start = end
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
	if s.closed || c.closed || ctx.Err() != nil {
		return WorkspaceTemplateFileReadGrant{}, workspaceops.ErrNotAuthorized
	}
	issued := 0
	for _, g := range s.grants {
		if !g.used {
			issued++
		}
	}
	if issued >= 32 {
		return WorkspaceTemplateFileReadGrant{}, problem("busy", "The host has 32 outstanding grants. Retry after redemption or expiry.")
	}
	token := rand.Text()
	deadline := s.now().Add(5 * time.Minute)
	s.grants[token] = &readGrant{owner: c, workspace: in.WorkspaceID, inventory: in.InventoryID, freshness: in.Freshness, handles: append([]string(nil), in.FileHandles...), deadline: deadline}
	if s.bookkeepingLocked() > 4<<20 {
		delete(s.grants, token)
		return WorkspaceTemplateFileReadGrant{}, problem("busy", "Preparation bookkeeping is full. Retry after expiry.")
	}
	return WorkspaceTemplateFileReadGrant{Grant: token, InventoryID: in.InventoryID, Freshness: in.Freshness, RedeemBy: deadline.UTC().Format(time.RFC3339), SelectedCount: len(rows)}, nil
}

func (p preparationFiles) BeginWorkspaceTemplateFileRead(caller context.Context, in BeginWorkspaceTemplateFileReadRequest) (WorkspaceTemplateFileReadSession, error) {
	s := p.service
	ctx, leave, err := s.enterConsumer(caller, p.owner)
	if err != nil {
		return WorkspaceTemplateFileReadSession{}, err
	}
	defer leave()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
	g := s.grants[in.Grant]
	if g == nil || g.owner != p.owner || g.workspace != in.WorkspaceID || g.inventory != in.InventoryID || g.freshness != in.Freshness {
		return WorkspaceTemplateFileReadSession{}, workspaceops.ErrNotAuthorized
	}
	if g.used {
		return WorkspaceTemplateFileReadSession{}, problem("grant_used", "This grant was already redeemed. Use its session or confirm again.")
	}
	if _, err = s.inventoryLocked(in.WorkspaceID, in.InventoryID, in.Freshness); err != nil {
		return WorkspaceTemplateFileReadSession{}, err
	}
	active := 0
	for _, r := range s.sessions {
		for _, state := range r.states {
			if state != "consumed" {
				active++
				break
			}
		}
	}
	if active >= 16 {
		return WorkspaceTemplateFileReadSession{}, problem("busy", "The host has 16 active read sessions. Retry after completion or expiry.")
	}
	if ctx.Err() != nil {
		return WorkspaceTemplateFileReadSession{}, ctx.Err()
	}
	token := rand.Text()
	deadline := s.now().Add(30 * time.Minute)
	states := map[string]string{}
	for _, h := range g.handles {
		states[h] = ""
	}
	s.sessions[token] = &readSession{owner: p.owner, workspace: g.workspace, inventory: g.inventory, freshness: g.freshness, states: states, deadline: deadline}
	if s.bookkeepingLocked() > 4<<20 {
		delete(s.sessions, token)
		return WorkspaceTemplateFileReadSession{}, problem("busy", "Preparation bookkeeping is full. Retry after expiry.")
	}
	g.used = true
	return WorkspaceTemplateFileReadSession{Session: token, InventoryID: g.inventory, Freshness: g.freshness, ReadBy: deadline.UTC().Format(time.RFC3339), Remaining: len(states)}, nil
}

func (p preparationFiles) ReadWorkspaceTemplateFiles(caller context.Context, token string, in ReadWorkspaceTemplateFilesRequest) (ReadWorkspaceTemplateFilesResult, error) {
	s := p.service
	empty := ReadWorkspaceTemplateFilesResult{InventoryID: in.InventoryID, Freshness: in.Freshness, Files: []WorkspaceTemplateBytes{}, Findings: []TemplateInventoryFinding{}}
	ctx, leave, err := s.enterConsumer(caller, p.owner)
	if err != nil {
		return empty, err
	}
	defer leave()
	if len(in.FileHandles) == 0 || len(in.FileHandles) > maxBatchFiles {
		return empty, problem("limit_exceeded", "Choose between one and 200 handles for a batch.")
	}
	s.mu.Lock()
	s.expireLocked()
	r := s.sessions[token]
	if r == nil || r.owner != p.owner || r.workspace != in.WorkspaceID || r.inventory != in.InventoryID || r.freshness != in.Freshness {
		s.mu.Unlock()
		return empty, workspaceops.ErrNotAuthorized
	}
	inv, err := s.inventoryLocked(in.WorkspaceID, in.InventoryID, in.Freshness)
	if err != nil {
		delete(s.sessions, token)
		s.mu.Unlock()
		return empty, err
	}
	if s.busy[in.InventoryID] {
		s.mu.Unlock()
		return empty, problem("busy", "The inventory is being updated. Retry after it finishes.")
	}
	rows, err := preparedRows(inv, in.FileHandles)
	if err != nil {
		s.mu.Unlock()
		return empty, err
	}
	for _, handle := range in.FileHandles {
		state, ok := r.states[handle]
		if !ok {
			s.mu.Unlock()
			return empty, workspaceops.ErrNotAuthorized
		}
		if state == "consumed" {
			s.mu.Unlock()
			return empty, problem("already_read", "This file was already returned. Confirm again for a new read.")
		}
		if state != "" {
			s.mu.Unlock()
			return empty, problem("busy", "This file belongs to an active batch.")
		}
	}
	reservation := rand.Text()
	for _, handle := range in.FileHandles {
		r.states[handle] = reservation
	}
	if s.bookkeepingLocked() > 4<<20 {
		for _, h := range in.FileHandles {
			r.states[h] = ""
		}
		s.mu.Unlock()
		return empty, problem("busy", "Preparation bookkeeping is full. Retry after work finishes.")
	}
	inv.Reads++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		inv.Reads--
		for _, handle := range in.FileHandles {
			if r.states[handle] == reservation {
				r.states[handle] = ""
			}
		}
		s.mu.Unlock()
	}()
	observation, err := s.observeBoundInventory(ctx, inv)
	if err != nil || observation.Folder == nil {
		if ctx.Err() != nil {
			return empty, ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return empty, err
		}
		return empty, problem("stale_inventory", "The primary folder is unavailable. Refresh and confirm again.")
	}
	files, findings, err := readBatch(ctx, *observation.Folder, rows, func(ctx context.Context) error { return s.verifyInventory(ctx, inv) })
	if err != nil {
		return empty, err
	}
	if len(findings) > 0 {
		s.mu.Lock()
		for _, finding := range findings {
			if finding.Code == "stale_inventory" || finding.Code == "file_changed" || finding.Code == "file_missing" || finding.Code == "path_refused" {
				delete(s.sessions, token)
				inv.View.Freshness = rand.Text()
				s.retireSupersededLocked(in.InventoryID, inv.View.Freshness)
				for n := range inv.View.Files {
					row := &inv.View.Files[n]
					if row.ItemID == finding.ItemID {
						row.Prepared = false
						row.Revision = ""
						row.Handle = rand.Text()
					}
				}
			}
		}
		s.mu.Unlock()
		empty.Findings = findings
		return empty, nil
	}
	s.mu.Lock()
	valid := !s.closed && !p.owner.closed && s.sessions[token] == r && s.now().Before(r.deadline) && s.inventories[in.InventoryID] == inv && inv.View.Freshness == in.Freshness && ctx.Err() == nil
	if valid {
		for _, handle := range in.FileHandles {
			r.states[handle] = "consumed"
		}
	}
	s.mu.Unlock()
	if !valid {
		return empty, workspaceops.ErrNotAuthorized
	}
	empty.Files = files
	return empty, nil
}

func (s *Service) BeginForPage(ctx context.Context, in BeginWorkspaceTemplateFileReadRequest) (WorkspaceTemplateFileReadSession, error) {
	s.mu.Lock()
	g := s.grants[in.Grant]
	var c *consumer
	if g != nil {
		c = g.owner
	}
	s.mu.Unlock()
	if c == nil {
		return WorkspaceTemplateFileReadSession{}, workspaceops.ErrNotAuthorized
	}
	return (preparationFiles{service: s, owner: c}).BeginWorkspaceTemplateFileRead(ctx, in)
}
func (s *Service) ReadForPage(ctx context.Context, token string, in ReadWorkspaceTemplateFilesRequest) (ReadWorkspaceTemplateFilesResult, error) {
	s.mu.Lock()
	r := s.sessions[token]
	var c *consumer
	if r != nil {
		c = r.owner
	}
	s.mu.Unlock()
	if c == nil {
		return ReadWorkspaceTemplateFilesResult{}, workspaceops.ErrNotAuthorized
	}
	return (preparationFiles{service: s, owner: c}).ReadWorkspaceTemplateFiles(ctx, token, in)
}
