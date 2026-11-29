package workspaceops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"studio/internal/resource/localfs"
	"studio/internal/workspaces"
)

type Choice struct {
	Include  *bool  `json:"include,omitempty"`
	Conflict string `json:"conflict,omitempty"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

type PlanRequest struct {
	Kind         string            `json:"kind"`
	Target       string            `json:"target"`
	Name         string            `json:"name,omitempty"`
	CreateFolder bool              `json:"createFolder,omitempty"`
	Operation    string            `json:"operation,omitempty"`
	Choices      map[string]Choice `json:"choices,omitempty"`
	Origin       json.RawMessage   `json:"origin,omitempty"`
}

// FileObservation distinguishes absence from unreadability. A host must leave
// Revision empty and set Code when it cannot positively observe an existing file.
type FileObservation struct {
	Exists    bool   `json:"exists"`
	Directory bool   `json:"directory"`
	Revision  string `json:"revision,omitempty"`
	Text      bool   `json:"text"`
	Code      string `json:"code,omitempty"`
}

type AppliedItem struct {
	Kind     string `json:"kind,omitempty"`
	Key      string `json:"key"`
	Revision string `json:"revision,omitempty"`
	Resource string `json:"resource,omitempty"`
}

// Environment is one host snapshot. It contains no mutating callbacks and is
// hashed into the plan so a changed target cannot inherit an earlier approval.
type Environment struct {
	Target           string                       `json:"target"`
	Admission        string                       `json:"admission,omitempty"`
	Root             string                       `json:"root"`
	RootExists       bool                         `json:"rootExists"`
	Workspace        string                       `json:"workspace,omitempty"`
	CreatedBy        string                       `json:"createdBy,omitempty"`
	RegistryRevision string                       `json:"registryRevision"`
	Files            map[string]FileObservation   `json:"files"`
	Sources          map[string]SourceObservation `json:"sources,omitempty"`
	Applied          map[string]AppliedItem       `json:"applied,omitempty"`
	TemplateID       string                       `json:"templateId,omitempty"`
	TemplateRevision int                          `json:"templateRevision,omitempty"`
	BaseTemplate     *workspaces.Template         `json:"baseTemplate,omitempty"`
	TemplateDigest   string                       `json:"templateDigest,omitempty"`
}

type SourceObservation struct {
	Resource string `json:"resource,omitempty"`
	Revision string `json:"revision,omitempty"`
	Incoming string `json:"incoming"`
	Match    string `json:"match,omitempty"`
}

type PlannedItem struct {
	ID               string                     `json:"id"`
	Kind             string                     `json:"kind"`
	Key              string                     `json:"key"`
	Classification   string                     `json:"classification"`
	Action           string                     `json:"action"`
	ExpectedRevision string                     `json:"expectedRevision,omitempty"`
	Expected         string                     `json:"expected,omitempty"`
	Desired          string                     `json:"desired,omitempty"`
	Required         bool                       `json:"required"`
	Code             string                     `json:"code,omitempty"`
	Reason           string                     `json:"reason,omitempty"`
	Source           *workspaces.TemplateSource `json:"source,omitempty"`
}

type Plan struct {
	Digest            string        `json:"digest"`
	OperationRevision uint64        `json:"operationRevision,omitempty"`
	Request           PlanRequest   `json:"request"`
	Environment       Environment   `json:"environment"`
	TemplateID        string        `json:"templateId,omitempty"`
	TemplateRevision  int           `json:"templateRevision,omitempty"`
	TemplateDigest    string        `json:"templateDigest,omitempty"`
	Items             []PlannedItem `json:"items"`
}

// BuildPlan performs structural and registered source checks. It never writes,
// starts a provider, or asks an agent to interpret the package.
func BuildPlan(ctx context.Context, req PlanRequest, pkg *workspaces.TemplatePackage, env Environment) (Plan, error) {
	plan, err := buildPlan(ctx, req, pkg, env)
	if err == nil {
		return plan, nil
	}
	var classified *Problem
	if errors.As(err, &classified) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return plan, err
	}
	return plan, &Problem{Code: "plan_refused", Reason: err.Error()}
}

func buildPlan(ctx context.Context, req PlanRequest, pkg *workspaces.TemplatePackage, env Environment) (Plan, error) {
	p := Plan{Request: req, Environment: env, Items: []PlannedItem{}}
	if len(req.Origin) > 4096 || len(req.Origin) > 0 && !json.Valid(req.Origin) {
		return p, errors.New("the origin record must be valid JSON within 4 KiB")
	}
	if err := ctx.Err(); err != nil {
		return p, err
	}
	if req.Target == "" || env.Target != req.Target || env.Root == "" || (req.Kind != "create" && req.Kind != "update" && req.Kind != "team") {
		return p, errors.New("invalid operation target")
	}
	if req.Kind == "create" && env.Workspace != "" && (req.Operation == "" || env.CreatedBy != req.Operation) {
		return p, errors.New("folder_in_use")
	}
	if req.Kind != "create" && env.Workspace == "" {
		return p, errors.New("workspace_unavailable")
	}
	if req.Kind == "create" {
		i := PlannedItem{ID: "@workspace", Kind: "workspace", Key: env.Root, Action: "create", Required: true}
		if !env.RootExists && !req.CreateFolder {
			i.Code = "folder_missing"
			i.Reason = "The main folder must exist or be selected for creation."
		}
		p.Items = append(p.Items, i)
	}
	if pkg != nil {
		t := pkg.Template
		p.TemplateID = t.ID
		p.TemplateRevision = t.Revision
		p.TemplateDigest = pkg.Digest
		if req.Kind == "update" && env.TemplateID != "" && env.TemplateID != t.ID {
			return p, errors.New("the update belongs to another template")
		}
		if env.TemplateID == t.ID && env.TemplateRevision == t.Revision && env.TemplateDigest != "" && env.TemplateDigest != pkg.Digest {
			return p, errors.New("reused_revision")
		}
		sources := t.Sources
		if req.Kind == "team" {
			sources = nil
		}
		for _, s := range sources {
			i := PlannedItem{ID: s.ID, Kind: "source", Key: s.Kind + ":" + s.ID, Action: "attach", Required: s.Required, Source: &s}
			if excluded(req, s.ID) {
				i.Action = "skip"
			} else if kind, ok := workspaces.LookupSourceKind(s.Kind); !ok {
				i.Code = "source_unavailable"
				i.Reason = "This source kind is unavailable in this build."
			} else {
				x := s.ExportSource()
				if kind.Read != nil {
					cleaned, err := kind.Read(x)
					if err != nil {
						i.Code = "invalid_source"
						i.Reason = "The source locator was refused by its registered kind."
					} else {
						x = cleaned
					}
				}
				clean := s
				clean.Locator = map[string]json.RawMessage{}
				clean.Connection = ""
				for key, value := range x.Extra {
					if key == "connection" {
						_ = json.Unmarshal(value, &clean.Connection)
					} else {
						clean.Locator[key] = append(json.RawMessage{}, value...)
					}
				}
				i.Source = &clean
				if i.Code == "" && kind.Check != nil {
					bounded, cancel := context.WithTimeout(ctx, 8*time.Second)
					reason := kind.Check(bounded, x)
					checkErr := bounded.Err()
					cancel()
					if reason != "" || checkErr != nil {
						i.Code = "source_check"
						i.Reason = "The source access check did not succeed."
					}
				}
				observation := env.Sources[s.ID]
				i.Desired = observation.Incoming
				i.Expected = observation.Match
				i.Classification = "added"
				if applied, owned := env.Applied[s.ID]; owned && applied.Resource != "" {
					i.Expected = observation.Resource
					i.ExpectedRevision = observation.Revision
					i.Action = "keep"
					i.Classification = "changed"
					if observation.Revision == observation.Incoming && observation.Resource != "" {
						i.Action, i.Classification = "same", "same"
					} else if observation.Revision != applied.Revision {
						i.Classification = "changed-here-and-there"
						if observation.Incoming == applied.Revision {
							i.Classification = "kept-local"
						}
					}
					if include := req.Choices[s.ID].Include; include != nil && *include && i.Action != "same" {
						i.Action = "replace-source"
						if observation.Resource == "" {
							i.Action = "attach"
						}
						if observation.Match != "" && observation.Match != observation.Resource {
							i.Code, i.Reason = "source_conflict", "Another attached source already has the incoming locator."
						}
					}
				} else if observation.Match != "" {
					i.Action, i.Classification = "same", "same"
				}
			}
			p.Items = append(p.Items, i)
		}
		if t.Folder != nil && req.Kind != "team" {
			for _, dir := range t.Folder.Directories {
				i := PlannedItem{ID: "directory:" + dir, Kind: "directory", Key: dir, Action: "mkdir", Required: true}
				obs, ok := env.Files[dir]
				if !ok {
					return p, errors.New("directory observation missing")
				}
				if obs.Code != "" {
					i.Code = obs.Code
					i.Reason = "The directory could not be inspected."
				} else if obs.Exists {
					if obs.Directory {
						i.Action = "same"
					} else {
						i.Code = "path_conflict"
						i.Reason = "A file occupies the directory path."
					}
				}
				if excluded(req, i.ID) {
					i.Action = "skip"
					i.Code = ""
					i.Reason = ""
				}
				p.Items = append(p.Items, i)
			}
			for _, f := range t.Folder.Files {
				i := PlannedItem{ID: f.ID, Kind: "file", Key: f.Path, Action: "create", Classification: "new", Desired: f.SHA256, Required: !f.Optional}
				obs, ok := env.Files[f.Path]
				if !ok {
					return p, errors.New("file observation missing")
				}
				if obs.Code != "" {
					i.Code = obs.Code
					i.Reason = "The stock file destination could not be inspected."
				} else if obs.Directory {
					i.Code = "path_conflict"
					i.Reason = "A directory occupies the stock file path."
				} else if obs.Exists {
					i.Expected = obs.Revision
					i.Classification = "conflict"
					i.Action = "keep"
					if obs.Revision == "" {
						i.Code = "unreadable"
						i.Reason = "The existing file revision could not be read."
					} else if obs.Revision == f.SHA256 {
						i.Classification = "same"
						i.Action = "same"
					} else if req.Kind == "update" {
						i.Classification = "edited-locally"
						if have, ok := env.Applied[f.ID]; ok && have.Key == f.Path && have.Revision == obs.Revision {
							i.Classification = "unchanged-since-applied"
						}
					}
					choice := req.Choices[f.ID].Conflict
					if choice != "" && choice != "keep" && i.Classification != "same" {
						switch choice {
						case "beside":
							ext := path.Ext(f.Path)
							i.Key = strings.TrimSuffix(f.Path, ext) + ".r" + decimal(t.Revision) + ext
							i.Action = "create"
							i.Expected = ""
							beside, ok := env.Files[i.Key]
							if !ok {
								return p, errors.New("incoming-beside observation missing")
							}
							if beside.Exists || beside.Code != "" {
								i.Code = "conflict"
								i.Reason = "The incoming-beside destination is unavailable."
							}
						case "replace":
							if req.Kind == "update" && i.Classification != "unchanged-since-applied" {
								i.Code = "conflict"
								i.Reason = "A locally edited file cannot be replaced by an update."
							} else {
								b, _ := pkg.File(f.ID)
								if !obs.Text || !utf8.Valid(b) || len(b) > localfs.MaxText || strings.ContainsRune(string(b), 0) {
									i.Code = "binary_replace"
									i.Reason = "Replacement requires text within the text writer's limit."
								} else {
									i.Action = "replace"
								}
							}
						default:
							return p, errors.New("unknown conflict choice")
						}
					}
				}
				if excluded(req, f.ID) {
					i.Action = "skip"
					i.Code = ""
					i.Reason = ""
				}
				p.Items = append(p.Items, i)
			}
		}
		if t.Team != nil {
			for _, role := range append([]workspaces.TemplateRole{t.Team.Lead}, t.Team.Members...) {
				i := PlannedItem{ID: role.ID, Kind: "role", Key: role.ID, Action: "allocate", Required: !role.Optional, Code: "team_not_available", Reason: "Team execution is not available in this stage."}
				if excluded(req, role.ID) {
					i.Action = "skip"
					i.Code = ""
					i.Reason = ""
				}
				p.Items = append(p.Items, i)
			}
			for _, group := range t.Team.Groups {
				i := PlannedItem{ID: group.ID, Kind: "group", Key: group.ID, Action: "group", Required: true, Code: "team_not_available", Reason: "Group execution is not available in this stage."}
				if excluded(req, group.ID) {
					i.Action = "skip"
					i.Code = ""
					i.Reason = ""
				}
				p.Items = append(p.Items, i)
			}
			for n := range t.Team.Budgets {
				id := "@budget:" + decimal(n)
				i := PlannedItem{ID: id, Kind: "budget", Key: id, Action: "budget", Required: true, Code: "team_not_available", Reason: "Team allowance execution is not available in this stage."}
				if excluded(req, id) {
					i.Action = "skip"
					i.Code = ""
					i.Reason = ""
				}
				p.Items = append(p.Items, i)
			}
		}
		if req.Kind == "update" {
			present := map[string]bool{}
			for _, item := range p.Items {
				present[item.ID] = true
			}
			ids := make([]string, 0, len(env.Applied))
			for id := range env.Applied {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				old := env.Applied[id]
				if !present[id] && (old.Kind == "file" || old.Kind == "source" || old.Kind == "directory") {
					p.Items = append(p.Items, PlannedItem{ID: id, Kind: old.Kind, Key: old.Key, Classification: "suggested-removal", Action: "keep", Reason: "The item is absent from the incoming template and remains in the workspace."})
				}
			}
		}
		p.Items = append(p.Items, PlannedItem{ID: "@template", Kind: "template", Key: pkg.Digest, Action: "record", Required: true})
	}
	for index := range p.Items {
		item := &p.Items[index]
		if (item.Kind != "file" && item.Kind != "directory") || (item.Action != "create" && item.Action != "replace" && item.Action != "mkdir") {
			continue
		}
		for _, parent := range p.Items {
			if parent.Kind == "directory" && parent.Action == "skip" && strings.HasPrefix(item.Key, parent.Key+"/") {
				item.Code, item.Reason = "parent_not_selected", "The destination requires a directory that was explicitly left out."
			}
		}
	}
	known := map[string]PlannedItem{}
	for _, item := range p.Items {
		known[item.ID] = item
	}
	for id, choice := range req.Choices {
		item, ok := known[id]
		if !ok {
			return p, errors.New("a choice names an unknown plan item")
		}
		if choice.Conflict != "" && item.Kind != "file" {
			return p, errors.New("conflict choices apply only to files")
		}
		if (choice.Provider != "" || choice.Model != "") && item.Kind != "role" {
			return p, errors.New("program and model choices apply only to roles")
		}
		if (id == "@workspace" || id == "@template") && choice.Include != nil && !*choice.Include {
			return p, errors.New("operation bookkeeping cannot be omitted")
		}
		if choice.Conflict != "" && choice.Conflict != "keep" && choice.Conflict != "beside" && choice.Conflict != "replace" {
			return p, errors.New("unknown conflict choice")
		}
	}
	digest, err := planDigest(p)
	if err != nil {
		return p, err
	}
	p.Digest = digest
	return p, nil
}

func planDigest(p Plan) (string, error) {
	p.Digest = ""
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func excluded(req PlanRequest, id string) bool { v := req.Choices[id].Include; return v != nil && !*v }

func decimal(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
