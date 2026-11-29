package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"studio/internal/statefile"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

type workspaceOperationState struct {
	once    sync.Once
	service *workspaceops.Service
}
type workspaceOperationPersonKey struct{}

type WorkspaceOperationRequest struct {
	workspaceops.PlanRequest
	Package []byte `json:"package,omitempty"`
}

func (a *App) workspaceOperationContext(person bool) context.Context {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if person {
		ctx = context.WithValue(ctx, workspaceOperationPersonKey{}, true)
	}
	return ctx
}

func (a *App) operationService() *workspaceops.Service {
	a.workspaceOperations.once.Do(func() {
		a.workspaceOperations.service = workspaceops.NewService(filepath.Join(configDir(), "operations"), workspaceops.Ports{
			Observe: a.observeWorkspaceOperation,
			Authorize: func(ctx context.Context, _ workspaceops.Plan) (string, error) {
				if a.startupErr != nil {
					return "", a.startupErr
				}
				if ctx.Value(workspaceOperationPersonKey{}) != true {
					return "", workspaceops.ErrNotAuthorized
				}
				return "page_" + rand.Text(), nil
			},
			Apply:     a.applyWorkspaceOperation,
			Reconcile: a.reconcileWorkspaceOperation,
		})
	})
	return a.workspaceOperations.service
}

func normalizeWorkspaceOperation(req workspaceops.PlanRequest) (workspaceops.PlanRequest, error) {
	if req.Kind != "create" {
		return req, nil
	}
	if !filepath.IsAbs(req.Target) {
		return req, errors.New("the main folder needs an absolute path")
	}
	root := filepath.Clean(req.Target)
	// Resolve existing parents as well as an existing root, without requiring
	// a folder selected for creation to exist during planning.
	missing := []string{}
	at := root
	for {
		resolved, err := filepath.EvalSymlinks(at)
		if err == nil {
			root = resolved
			for i := len(missing) - 1; i >= 0; i-- {
				root = filepath.Join(root, missing[i])
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return req, errors.New("the main folder cannot be resolved")
		}
		parent := filepath.Dir(at)
		if parent == at {
			return req, errors.New("the main folder has no available parent")
		}
		missing = append(missing, filepath.Base(at))
		at = parent
	}
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
	}
	req.Target = root
	return req, nil
}

// These entry points belong to the trusted page bridge. No applet handler or
// product service can manufacture the private person context used by Begin and
// Resume. The review token is checked independently by the operation service.
func (a *App) PlanWorkspaceOperation(in WorkspaceOperationRequest) (workspaceops.Review, error) {
	req, err := normalizeWorkspaceOperation(in.PlanRequest)
	if err != nil {
		return workspaceops.Review{}, err
	}
	return a.operationService().Plan(a.workspaceOperationContext(false), req, in.Package)
}
func (a *App) BeginWorkspaceOperation(id, digest, confirmation string) (workspaceops.View, error) {
	return a.operationService().Begin(a.workspaceOperationContext(true), id, digest, confirmation)
}
func (a *App) ReadWorkspaceOperation(id string) (workspaceops.View, error) {
	return a.operationService().Read(id)
}
func (a *App) ListWorkspaceOperations(target string) ([]workspaceops.Record, error) {
	return a.operationService().List(target)
}
func (a *App) StopWorkspaceOperation(id, token string) (workspaceops.View, error) {
	return a.operationService().Stop(a.workspaceOperationContext(true), id, token)
}
func (a *App) ResumeWorkspaceOperation(id, digest, confirmation string) (workspaceops.View, error) {
	return a.operationService().Resume(a.workspaceOperationContext(true), id, digest, confirmation)
}

func (a *App) observeWorkspaceOperation(ctx context.Context, req workspaceops.PlanRequest, pkg *workspaces.TemplatePackage) (workspaceops.Environment, error) {
	if a.startupErr != nil {
		return workspaceops.Environment{}, a.startupErr
	}
	a.mu.Lock()
	records := workspaces.Copy(a.settings.WorkspaceRecords)
	a.mu.Unlock()
	index := -1
	root := req.Target
	if req.Kind == "create" {
		index = workspaces.IndexAt(records, root)
	} else {
		index = workspaces.Index(records, req.Target)
		if index < 0 {
			return workspaceops.Environment{}, errors.New("the workspace is no longer registered")
		}
		root = workspaces.ExecutionPath(records[index])
	}
	env := workspaceops.Environment{Target: req.Target, Root: root, Applied: map[string]workspaceops.AppliedItem{}, Sources: map[string]workspaceops.SourceObservation{}}
	canonical, err := normalizeWorkspaceOperation(workspaceops.PlanRequest{Kind: "create", Target: root})
	if err != nil {
		return env, err
	}
	env.Admission = canonical.Target
	info, err := os.Stat(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return env, errors.New("the main folder is unavailable")
	}
	if err == nil {
		if !info.IsDir() {
			return env, errors.New("the main folder path is not a directory")
		}
		env.RootExists = true
	}
	var registry any
	if index >= 0 {
		r := records[index]
		registry = r
		env.Workspace = r.ID
		env.CreatedBy = r.CreatedBy
		if r.Template != nil {
			env.TemplateID = r.Template.ID
			env.TemplateRevision = r.Template.Revision
			env.TemplateDigest = r.Template.Digest
			if r.Template.Digest != "" {
				data, err := statefile.ReadShared(filepath.Join(configDir(), "templates", r.Template.Digest+".json"))
				if err != nil {
					return env, errors.New("the applied template metadata is unavailable")
				}
				hash := sha256.Sum256(data)
				if hex.EncodeToString(hash[:]) != r.Template.Digest {
					return env, errors.New("the applied template metadata digest is invalid")
				}
				var base workspaces.Template
				if json.Unmarshal(data, &base) != nil || base.ID != r.Template.ID || base.Revision != r.Template.Revision {
					return env, errors.New("the applied template metadata is invalid")
				}
				env.BaseTemplate = &base
			}
			for id, item := range r.Template.Items {
				env.Applied[id] = workspaceops.AppliedItem{Kind: item.Kind, Key: item.Key, Revision: item.Revision, Resource: item.Resource}
			}
		}
		if pkg != nil {
			for _, from := range pkg.Template.Sources {
				exported := from.ExportSource()
				if kind, ok := workspaces.LookupSourceKind(from.Kind); ok && kind.Read != nil {
					var err error
					exported, err = kind.Read(exported)
					if err != nil {
						continue
					}
				}
				candidate := importedSource(WorkspaceImportSource{Kind: from.Kind, Name: from.Name}, exported)
				observation := workspaceops.SourceObservation{Incoming: operationSourceRevision(candidate)}
				for _, have := range r.Sources {
					if sameWorkspaceSource(have, candidate) {
						observation.Match = have.ID
					}
					if applied := env.Applied[from.ID]; applied.Resource == have.ID {
						observation.Resource = have.ID
						observation.Revision = operationSourceRevision(have)
					}
				}
				env.Sources[from.ID] = observation
			}
		}
	}
	b, err := json.Marshal(registry)
	if err != nil {
		return env, err
	}
	sum := sha256.Sum256(b)
	env.RegistryRevision = hex.EncodeToString(sum[:])
	if req.Kind == "team" {
		env.Files = map[string]workspaceops.FileObservation{}
		return env, nil
	}
	env.Files, err = workspaceops.ObserveFiles(ctx, root, env.RootExists, pkg)
	return env, err
}

func (a *App) applyWorkspaceOperation(ctx context.Context, r workspaceops.Record, item workspaceops.PlannedItem, pkg *workspaces.TemplatePackage) (workspaceops.StepResult, error) {
	if err := ctx.Err(); err != nil {
		return workspaceops.StepResult{}, err
	}
	switch item.Kind {
	case "workspace":
		return a.registerOperationWorkspace(r, item, pkg)
	case "source":
		return a.attachOperationSource(r, item)
	case "template":
		return a.recordOperationTemplate(r, pkg)
	}
	return workspaceops.StepResult{}, errors.New("this step is not available in this stage")
}

func (a *App) registerOperationWorkspace(r workspaceops.Record, item workspaceops.PlannedItem, pkg *workspaces.TemplatePackage) (workspaceops.StepResult, error) {
	info, err := os.Stat(item.Key)
	if errors.Is(err, os.ErrNotExist) {
		if !r.CreateFolder {
			return workspaceops.StepResult{}, errors.New("the main folder is no longer present and its creation was not confirmed")
		}
		if err = os.MkdirAll(item.Key, 0755); err != nil {
			return workspaceops.StepResult{}, err
		}
	} else if err != nil || !info.IsDir() {
		return workspaceops.StepResult{}, errors.New("the main folder is unavailable")
	}
	var id string
	err = a.updateSettings(func(s *Settings) error {
		if at := workspaces.IndexAt(s.WorkspaceRecords, item.Key); at >= 0 {
			if s.WorkspaceRecords[at].CreatedBy != r.ID {
				return errors.New("folder_in_use")
			}
			id = s.WorkspaceRecords[at].ID
			return nil
		}
		name := filepath.Base(item.Key)
		if pkg != nil {
			name = pkg.Template.WorkspaceName
			if name == "" {
				name = pkg.Template.Title
			}
		}
		if r.Name != "" {
			name = r.Name
		}
		id = "ws_" + rand.Text()
		source := WorkspaceSource{ID: "src_" + rand.Text(), Kind: workspaces.LocalFolder, Name: defaultWorkspaceLabel(name), Path: item.Key}
		s.WorkspaceRecords = append(s.WorkspaceRecords, WorkspaceRecord{ID: id, Name: defaultWorkspaceLabel(name), CreatedBy: r.ID, PrimarySourceID: source.ID, ExecutionPath: item.Key, Sources: []WorkspaceSource{source}})
		return ensureWorkspaceMountAliases(s.WorkspaceRecords)
	})
	if err != nil {
		return workspaceops.StepResult{}, err
	}
	a.emitSettingsChanged()
	a.emitWorkspaceMountChanged("workspace-created", id, "")
	return workspaceops.StepResult{State: "succeeded", Workspace: id, Resource: id}, nil
}

func (a *App) attachOperationSource(r workspaceops.Record, item workspaceops.PlannedItem) (workspaceops.StepResult, error) {
	if item.Source == nil {
		return workspaceops.StepResult{}, errors.New("the source intent is missing")
	}
	from := *item.Source
	source := importedSource(WorkspaceImportSource{Kind: from.Kind, Name: from.Name}, from.ExportSource())
	var id string
	err := a.updateSettings(func(s *Settings) error {
		at := workspaces.Index(s.WorkspaceRecords, r.Workspace)
		if at < 0 {
			return errors.New("the workspace is unavailable")
		}
		record := &s.WorkspaceRecords[at]
		if item.Action == "replace-source" {
			for _, have := range record.Sources {
				if have.ID != item.Expected && sameWorkspaceSource(have, source) {
					return errors.New("the incoming source is already attached elsewhere")
				}
			}
			for index, have := range record.Sources {
				if have.ID != item.Expected {
					continue
				}
				if operationSourceRevision(have) != item.ExpectedRevision || record.Template == nil || record.Template.Items[item.ID].Resource != have.ID {
					return errors.New("the source precondition changed")
				}
				id = have.ID
				source.ID, source.MountAlias = have.ID, have.MountAlias
				record.Sources[index] = source
				record.Template.Items[item.ID] = workspaces.AppliedTemplateItem{Kind: "source", Key: item.Key, Resource: id, Revision: operationSourceRevision(source), Operation: r.ID}
				return ensureWorkspaceMountAliases(s.WorkspaceRecords)
			}
			return errors.New("the source is no longer attached")
		}
		for _, have := range record.Sources {
			if sameWorkspaceSource(have, source) {
				if item.Expected != have.ID {
					return errors.New("the source precondition changed")
				}
				id = have.ID
				return nil
			}
		}
		if item.Expected != "" {
			return errors.New("the planned source is no longer attached")
		}
		id = source.ID
		record.Sources = append(record.Sources, source)
		if record.Template == nil {
			record.Template = &workspaces.AppliedTemplate{}
		}
		if record.Template.Items == nil {
			record.Template.Items = map[string]workspaces.AppliedTemplateItem{}
		}
		record.Template.Items[item.ID] = workspaces.AppliedTemplateItem{Kind: "source", Key: item.Key, Resource: id, Revision: operationSourceRevision(source), Operation: r.ID}
		return ensureWorkspaceMountAliases(s.WorkspaceRecords)
	})
	if err != nil {
		return workspaceops.StepResult{}, err
	}
	a.emitSettingsChanged()
	a.emitWorkspaceMountChanged("source-attached", r.Workspace, id)
	return workspaceops.StepResult{State: "succeeded", Resource: id}, nil
}

func (a *App) recordOperationTemplate(r workspaceops.Record, pkg *workspaces.TemplatePackage) (workspaceops.StepResult, error) {
	if pkg == nil || r.Template == nil {
		return workspaceops.StepResult{}, errors.New("the template intent is missing")
	}
	err := a.updateSettings(func(s *Settings) error {
		at := workspaces.Index(s.WorkspaceRecords, r.Workspace)
		if at < 0 {
			return errors.New("the workspace is unavailable")
		}
		record := &s.WorkspaceRecords[at]
		previous := record.Template
		meta := &workspaces.AppliedTemplate{ID: pkg.Template.ID, Revision: pkg.Template.Revision, Digest: pkg.Digest, Operation: r.ID, Origin: append(json.RawMessage{}, r.Template.Origin...), Items: map[string]workspaces.AppliedTemplateItem{}}
		if previous != nil {
			for id, item := range previous.Items {
				meta.Items[id] = item
			}
		}
		files := map[string]workspaces.TemplateFile{}
		if pkg.Template.Folder != nil {
			for _, f := range pkg.Template.Folder.Files {
				files[f.ID] = f
			}
		}
		for _, item := range r.Items {
			if item.State == "succeeded" && item.Kind == "directory" {
				meta.Items[item.ID] = workspaces.AppliedTemplateItem{Kind: "directory", Key: item.Key, Resource: item.Resource, Operation: r.ID}
			}
			if item.State == "succeeded" && item.Kind == "file" {
				file, ok := files[item.ID]
				if !ok {
					return errors.New("the completed file has no template declaration")
				}
				meta.Items[item.ID] = workspaces.AppliedTemplateItem{Kind: "file", Key: item.Key, Revision: file.SHA256, Resource: item.Resource, Operation: r.ID}
			}
		}
		record.Template = meta
		return nil
	})
	if err != nil {
		return workspaceops.StepResult{}, err
	}
	a.emitSettingsChanged()
	return workspaceops.StepResult{State: "succeeded", Resource: pkg.Digest}, nil
}

func (a *App) reconcileWorkspaceOperation(ctx context.Context, r workspaceops.Record, item workspaceops.PlannedItem, pkg *workspaces.TemplatePackage) (workspaceops.StepResult, error) {
	if err := ctx.Err(); err != nil {
		return workspaceops.StepResult{}, err
	}
	a.mu.Lock()
	records := workspaces.Copy(a.settings.WorkspaceRecords)
	a.mu.Unlock()
	if item.Kind == "workspace" {
		at := workspaces.IndexAt(records, item.Key)
		if at < 0 {
			return workspaceops.StepResult{State: "pending"}, nil
		}
		if records[at].CreatedBy == r.ID {
			return workspaceops.StepResult{State: "succeeded", Resource: records[at].ID, Workspace: records[at].ID}, nil
		}
		return workspaceops.StepResult{State: "unknown"}, nil
	}
	at := workspaces.Index(records, r.Workspace)
	if at < 0 {
		return workspaceops.StepResult{State: "unknown"}, nil
	}
	record := records[at]
	if item.Kind == "template" {
		if record.Template != nil && record.Template.Operation == r.ID && pkg != nil && record.Template.Digest == pkg.Digest {
			return workspaceops.StepResult{State: "succeeded", Resource: pkg.Digest}, nil
		}
		return workspaceops.StepResult{State: "pending"}, nil
	}
	if item.Kind == "source" && item.Source != nil {
		candidate := importedSource(WorkspaceImportSource{Kind: item.Source.Kind, Name: item.Source.Name}, item.Source.ExportSource())
		for _, source := range record.Sources {
			if sameWorkspaceSource(source, candidate) {
				owned := record.Template != nil && record.Template.Items[item.ID].Operation == r.ID && record.Template.Items[item.ID].Resource == source.ID
				if owned || item.Expected == source.ID {
					return workspaceops.StepResult{State: "succeeded", Resource: source.ID}, nil
				}
				return workspaceops.StepResult{State: "unknown"}, nil
			}
		}
		return workspaceops.StepResult{State: "pending"}, nil
	}
	return workspaceops.StepResult{State: "unknown"}, nil
}

// operationSourceRevision omits registry routing identities while retaining all
// editable source fields, including fields supplied by registered kinds.
func operationSourceRevision(source WorkspaceSource) string {
	source.ID, source.MountAlias = "", ""
	b, _ := json.Marshal(source)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
