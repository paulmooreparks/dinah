package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"studio/internal/bus"
	"studio/internal/resource/localfs"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

type templatePreparationState struct {
	once     sync.Once
	mu       sync.Mutex
	service  *templateprep.Service
	secret   string
	bindings map[string]*templatePreparationOwner
	closed   bool
	// Tests supply invented metadata without opening a bus or discovering chats.
	metadata func(context.Context) (bus.TemplatePreparationView, bool, error)
}

func (a *App) preparationService() *templateprep.Service {
	a.templatePreparation.once.Do(func() {
		a.templatePreparation.mu.Lock()
		defer a.templatePreparation.mu.Unlock()
		a.templatePreparation.secret = rand.Text()
		a.templatePreparation.bindings = map[string]*templatePreparationOwner{}
		a.templatePreparation.service = templateprep.NewService(a.workspaceOperationContext(false), a.observeTemplatePreparation)
		if a.templatePreparation.closed {
			a.templatePreparation.service.CloseAdmission()
		}
	})
	return a.templatePreparation.service
}

func (a *App) preparationItemID(kind, key string) string {
	h := hmac.New(sha256.New, []byte(a.templatePreparation.secret))
	h.Write([]byte(kind))
	h.Write([]byte{0})
	h.Write([]byte(key))
	return "item_" + hex.EncodeToString(h.Sum(nil))
}

func (a *App) InventoryWorkspaceTemplate(in templateprep.TemplateInventoryRequest) (templateprep.TemplateInventory, error) {
	view, err := a.preparationService().Inventory(a.workspaceOperationContext(false), in)
	return view, preparationPublicError(err)
}

func preparationPublicError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, workspaceops.ErrNotAuthorized) {
		return err
	}
	return workspaceops.PublicError(err)
}

func (a *App) preparationMetadata(ctx context.Context) (bus.TemplatePreparationView, bool, error) {
	a.templatePreparation.mu.Lock()
	read := a.templatePreparation.metadata
	a.templatePreparation.mu.Unlock()
	if read != nil {
		return read(ctx)
	}
	a.busMu.Lock()
	host := a.busService
	a.busMu.Unlock()
	var view bus.TemplatePreparationView
	if host == nil {
		return view, false, nil
	}
	opened, err := host.IfOpen(func(b *bus.Bus) error { var err error; view, err = b.TemplatePreparationMetadata(ctx); return err })
	return view, opened, err
}

func (a *App) observeTemplatePreparation(ctx context.Context, workspace string) (templateprep.Observation, error) {
	if err := ctx.Err(); err != nil {
		return templateprep.Observation{}, err
	}
	a.mu.Lock()
	var record workspaces.Record
	var snapshotErr error
	found := 0
	for _, candidate := range a.settings.WorkspaceRecords {
		if candidate.ID == workspace {
			found++
			if err := preparationRecordLimit(candidate); err != nil {
				snapshotErr = err
				continue
			}
			record = workspaces.Copy([]workspaces.Record{{ID: candidate.ID, PrimarySourceID: candidate.PrimarySourceID, ExecutionPath: candidate.ExecutionPath, Sources: candidate.Sources}})[0]
		}
	}
	a.mu.Unlock()
	if found != 1 {
		return templateprep.Observation{}, &workspaceops.Problem{Code: "workspace_unavailable", Reason: "Choose an existing registered workspace."}
	}
	if snapshotErr != nil {
		return templateprep.Observation{}, snapshotErr
	}
	view := templateprep.Observation{Sources: []templateprep.SourceCandidate{}, Teams: []templateprep.TeamCandidate{}}
	if len(record.Sources) > 2000 {
		return view, &workspaceops.Problem{Code: "limit_exceeded", Reason: "The workspace has too many source candidates."}
	}
	primary, ok := workspaces.PrimarySource(record)
	view.Mapping = record.ID + "\x00" + record.PrimarySourceID
	if ok {
		root, err := filepath.EvalSymlinks(primary.Path)
		if err == nil {
			if info, statErr := os.Stat(root); statErr == nil && info.IsDir() {
				root, err = filepath.Abs(root)
				if err == nil {
					view.Folder = &localfs.Folder{Root: root}
					view.Mapping += "\x00" + primary.ID + "\x00" + root
				}
			}
		}
	}
	if view.Folder == nil {
		view.Findings = append(view.Findings, templateprep.TemplateInventoryFinding{Code: "folder_unavailable", Reason: "The workspace's primary local folder is unavailable."})
	}
	for _, source := range record.Sources {
		if workspaces.IsLocalSource(source) {
			continue
		}
		id := a.preparationItemID("source", workspace+"\x00"+source.ID)
		projected, err := workspaces.ProjectTemplateSource(source, id)
		if err != nil {
			view.Findings = append(view.Findings, templateprep.TemplateInventoryFinding{ItemID: id, Code: "source_not_representable", Reason: "A registered source cannot be represented as a portable template."})
			continue
		}
		view.Sources = append(view.Sources, templateprep.SourceCandidate{Key: source.ID, Source: projected})
	}
	metadata, opened, err := a.preparationMetadata(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return templateprep.Observation{}, err
		}
		return templateprep.Observation{}, &workspaceops.Problem{Code: "metadata_unavailable", Reason: "The bounded team metadata snapshot is unavailable."}
	}
	if !opened {
		view.Findings = append(view.Findings, templateprep.TemplateInventoryFinding{Code: "team_metadata_unavailable", Reason: "Team metadata is unavailable without an already open local bus."})
	} else {
		view.Teams, err = a.projectPreparationTeams(record, metadata)
		if err != nil {
			return templateprep.Observation{}, err
		}
	}
	// Only effective projected metadata participates. Heartbeats, unread counts
	// and other runtime activity must not invalidate confirmed file authority.
	encoded, err := json.Marshal(struct {
		Sources  []templateprep.SourceCandidate
		Teams    []templateprep.TeamCandidate
		Findings []templateprep.TemplateInventoryFinding
	}{view.Sources, view.Teams, view.Findings})
	if err != nil || len(encoded) > 16<<20 {
		return templateprep.Observation{}, &workspaceops.Problem{Code: "limit_exceeded", Reason: "The template candidate metadata exceeds its byte budget."}
	}
	digest := sha256.Sum256(encoded)
	view.MetadataRevision = hex.EncodeToString(digest[:])
	return view, ctx.Err()
}

// Preflight the selected fields before cloning their backing byte arrays.
func preparationRecordLimit(record workspaces.Record) error {
	refused := func() error {
		return &workspaceops.Problem{Code: "limit_exceeded", Reason: "The workspace source metadata exceeds its inventory limits."}
	}
	if len(record.Sources) > 2000 {
		return refused()
	}
	remaining := 16 << 20
	charge := func(size int) bool {
		if size > remaining {
			return false
		}
		remaining -= size
		return true
	}
	for _, value := range []string{record.ID, record.PrimarySourceID, record.ExecutionPath} {
		if !charge(len(value)) {
			return refused()
		}
	}
	seen := map[string]bool{}
	for _, source := range record.Sources {
		if source.ID == "" || seen[source.ID] {
			return &workspaceops.Problem{Code: "invalid_source_mapping", Reason: "The workspace has ambiguous source identities."}
		}
		seen[source.ID] = true
		for _, value := range []string{source.ID, source.Name, source.Kind, source.Path, source.MountAlias, source.AliasKey} {
			if !charge(len(value)) {
				return refused()
			}
		}
		for key, value := range source.Extra {
			if !charge(len(key)) || !charge(len(value)) {
				return refused()
			}
		}
	}
	return nil
}
