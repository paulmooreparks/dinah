package workspaceops

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"studio/internal/filelock"
	"studio/internal/statefile"
	"studio/internal/workspaces"
)

var ErrNotAuthorized = &Problem{Code: "not_authorized", Reason: "The operation was not confirmed on the person's page."}

// Ports are trusted host bindings. Authorize must obtain its evidence from the
// person path; a request's copied plan or claimed identity is never authority.
type Ports struct {
	Observe   func(context.Context, PlanRequest, *workspaces.TemplatePackage) (Environment, error)
	Authorize func(context.Context, Plan) (string, error)
	Apply     func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error)
	Reconcile func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error)
	// CheckChat accepts a chat the person picked to settle a role's unknown
	// outcome. It must be a chat of the operation's workspace that no team
	// placement has claimed.
	CheckChat func(context.Context, Record, string) error
}

type Action struct {
	Kind        string   `json:"kind"`
	Token       string   `json:"token"`
	Item        string   `json:"item,omitempty"`
	Resolutions []string `json:"resolutions,omitempty"`
}
type Review struct {
	Plan
	Actions []Action `json:"actions"`
}
type View struct {
	Record
	Actions []Action               `json:"actions"`
	Summary Summary                `json:"summary"`
	Roles   map[string]RoleReceipt `json:"roles,omitempty"`
}

type Summary struct {
	Done     int `json:"done"`
	NotDone  int `json:"notDone"`
	Unknown  int `json:"unknown"`
	Declined int `json:"declined"`
}

type savedPlan struct {
	Version int    `json:"version"`
	Plan    Plan   `json:"plan"`
	Package []byte `json:"package,omitempty"`
}
type reviewedPlan struct {
	savedPlan
	expires time.Time
	bytes   int64
}

type Service struct {
	journal       Journal
	ports         Ports
	mu            sync.Mutex
	reviews       map[string]reviewedPlan
	key           []byte
	retainedBytes int64
	reviewLimit   int64
	largePlans    int
	activePlans   int
}

func NewService(dir string, ports Ports) *Service {
	return &Service{journal: Journal{Dir: dir}, ports: ports, reviews: map[string]reviewedPlan{}, key: []byte(rand.Text()), reviewLimit: 512 << 20}
}

func decodePackage(data []byte) (*workspaces.TemplatePackage, error) {
	if len(data) == 0 {
		return nil, nil
	}
	return workspaces.ReadTemplate(data)
}

func (s *Service) Plan(ctx context.Context, req PlanRequest, data []byte) (Review, error) {
	if err := ctx.Err(); err != nil {
		return Review{}, err
	}
	if err := workspaces.CheckTemplatePackageSize(len(data)); err != nil {
		return Review{}, &Problem{Code: "encoded_package_limit", Reason: err.Error()}
	}
	s.mu.Lock()
	large := len(data) > 16<<20
	if s.activePlans >= 4 {
		s.mu.Unlock()
		return Review{}, &Problem{Code: "planning_busy", Reason: "Four workspace plans are in progress. Retry when one finishes."}
	}
	if large {
		if s.largePlans >= 2 {
			s.mu.Unlock()
			return Review{}, &Problem{Code: "large_plan_busy", Reason: "Two large template plans are in progress. Retry when one finishes."}
		}
		s.largePlans++
	}
	s.activePlans++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.activePlans--
		if large {
			s.largePlans--
		}
		s.mu.Unlock()
	}()
	if s.ports.Observe == nil {
		return Review{}, errors.New("workspace planning is unavailable")
	}
	// The caller keeps its input immutable until return. Admission precedes this copy.
	data = append([]byte(nil), data...)
	pkg, err := decodePackage(data)
	if err != nil {
		var limit *workspaces.TemplateLimitError
		if errors.As(err, &limit) {
			return Review{}, &Problem{Code: limit.Code, Reason: limit.Reason}
		}
		return Review{}, &Problem{Code: "invalid_package", Reason: err.Error()}
	}
	p, err := s.build(ctx, req, pkg)
	if err != nil {
		return Review{}, err
	}
	token := rand.Text()
	encoded, err := json.Marshal(p)
	if err != nil {
		return Review{}, err
	}
	var cached Plan
	if err = json.Unmarshal(encoded, &cached); err != nil {
		return Review{}, err
	}
	bundle := reviewedPlan{savedPlan: savedPlan{Version: 1, Plan: cached, Package: data}, expires: time.Now().Add(5 * time.Minute), bytes: int64(len(data)) + int64(len(encoded))}
	s.mu.Lock()
	for key, old := range s.reviews {
		if time.Now().After(old.expires) {
			s.retainedBytes -= old.bytes
			delete(s.reviews, key)
		}
	}
	if len(s.reviews) >= 64 {
		s.mu.Unlock()
		return Review{}, &Problem{Code: "review_budget_exceeded", Reason: "There are 64 pending workspace reviews. Retry after reviews expire."}
	}
	if bundle.bytes > s.reviewLimit-s.retainedBytes {
		s.mu.Unlock()
		return Review{}, &Problem{Code: "review_budget_exceeded", Reason: "Pending template reviews fill the 512 MiB review budget. Retry after reviews expire."}
	}
	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return Review{}, err
	}
	s.reviews[token] = bundle
	s.retainedBytes += bundle.bytes
	s.mu.Unlock()
	// Detach the representation from the cached review's maps and slices.
	b, _ := json.Marshal(p)
	var detached Plan
	_ = json.Unmarshal(b, &detached)
	kind := "begin"
	if req.Operation != "" {
		kind = "resume"
	}
	return Review{Plan: detached, Actions: []Action{{Kind: kind, Token: token}}}, nil
}

func (s *Service) build(ctx context.Context, req PlanRequest, pkg *workspaces.TemplatePackage) (Plan, error) {
	env, err := s.ports.Observe(ctx, req, pkg)
	if err != nil {
		return Plan{}, err
	}
	p, err := BuildPlan(ctx, req, pkg, env)
	if err != nil {
		return p, err
	}
	if req.Operation == "" {
		return p, nil
	}
	r, err := s.journal.Read(req.Operation)
	if err != nil {
		return p, err
	}
	if r.Target != env.Target || r.Kind != req.Kind {
		return p, errors.New("the remaining plan belongs to another operation")
	}
	old, err := s.load(r.PlanDigest)
	if err != nil {
		return p, err
	}
	if old.Plan.TemplateDigest != p.TemplateDigest {
		return p, errors.New("resume cannot replace the operation's template")
	}
	p.OperationRevision = r.Rev
	prior := map[string]int{}
	for i, item := range old.Plan.Items {
		prior[item.ID] = i
	}
	for i, item := range p.Items {
		at, ok := prior[item.ID]
		if !ok || at >= len(r.Items) {
			continue
		}
		previous := r.Items[at]
		if previous.State != "succeeded" && previous.State != "declined" && previous.State != "skipped" {
			continue
		}
		before := old.Plan.Items[at]
		if before.Key != item.Key || before.Desired != item.Desired {
			return p, errors.New("a completed item cannot be retargeted on resume")
		}
		p.Items[i].Action = "recorded"
		p.Items[i].Classification = "applied"
		p.Items[i].Code = ""
		p.Items[i].Reason = ""
	}
	p.Digest, err = planDigest(p)
	return p, err
}

func (s *Service) checkedReview(ctx context.Context, digest, token string) (savedPlan, string, error) {
	s.mu.Lock()
	review, ok := s.reviews[token]
	s.mu.Unlock()
	if !ok || time.Now().After(review.expires) || review.Plan.Digest != digest {
		return savedPlan{}, "", ErrNotAuthorized
	}
	if s.ports.Authorize == nil {
		return savedPlan{}, "", ErrNotAuthorized
	}
	pkg, err := decodePackage(review.Package)
	if err != nil {
		return savedPlan{}, "", err
	}
	current, err := s.build(ctx, review.Plan.Request, pkg)
	if err != nil {
		return savedPlan{}, "", err
	}
	if current.Digest != digest {
		return savedPlan{}, "", ErrStale
	}
	receipt, err := s.ports.Authorize(ctx, current)
	if err != nil || receipt == "" {
		return savedPlan{}, "", ErrNotAuthorized
	}
	return review.savedPlan, receipt, nil
}

func (s *Service) planPath(digest string) (string, error) {
	if len(digest) != 64 {
		return "", errors.New("invalid plan digest")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", err
	}
	return filepath.Join(s.journal.Dir, "plans", digest+".json"), nil
}

func (s *Service) save(p savedPlan) error {
	if pkg, err := decodePackage(p.Package); err != nil {
		return err
	} else if pkg != nil {
		cache := filepath.Join(filepath.Dir(s.journal.Dir), "templates", pkg.Digest+".json")
		if err := statefile.Update(cache, func(previous []byte) ([]byte, error) {
			if previous != nil {
				hash := sha256.Sum256(previous)
				if hex.EncodeToString(hash[:]) != pkg.Digest {
					return nil, errors.New("the cached template digest is invalid")
				}
				return nil, nil
			}
			return append([]byte(nil), pkg.Document...), nil
		}); err != nil {
			return err
		}
	}
	path, err := s.planPath(p.Plan.Digest)
	if err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return statefile.Update(path, func(previous []byte) ([]byte, error) {
		if previous != nil {
			var old savedPlan
			if json.Unmarshal(previous, &old) != nil {
				return nil, errors.New("invalid saved plan")
			}
			hash, err := planDigest(old.Plan)
			if err != nil || hash != p.Plan.Digest {
				return nil, errors.New("saved plan digest mismatch")
			}
			pkg, err := decodePackage(old.Package)
			if err != nil || (pkg == nil && p.Plan.TemplateDigest != "") || (pkg != nil && pkg.Digest != p.Plan.TemplateDigest) {
				return nil, errors.New("saved package digest mismatch")
			}
			return nil, nil
		}
		return b, nil
	})
}

func (s *Service) load(digest string) (savedPlan, error) {
	var p savedPlan
	path, err := s.planPath(digest)
	if err != nil {
		return p, err
	}
	b, err := statefile.ReadShared(path)
	if err != nil {
		return p, err
	}
	if json.Unmarshal(b, &p) != nil || p.Version != 1 {
		return p, errors.New("invalid saved plan")
	}
	hash, err := planDigest(p.Plan)
	if err != nil || hash != digest || p.Plan.Digest != digest {
		return p, errors.New("saved plan digest mismatch")
	}
	pkg, err := decodePackage(p.Package)
	if err != nil {
		return p, err
	}
	if (pkg == nil && p.Plan.TemplateDigest != "") || (pkg != nil && pkg.Digest != p.Plan.TemplateDigest) {
		return p, errors.New("saved package digest mismatch")
	}
	return p, nil
}

func itemsForPlan(p Plan) []Item {
	items := make([]Item, len(p.Items))
	for i, item := range p.Items {
		precondition := item.Expected
		if item.ExpectedRevision != "" {
			precondition = item.ExpectedRevision
		}
		items[i] = Item{ID: item.ID, Kind: item.Kind, Key: item.Key, State: "pending", PlanRevision: 1, Precondition: precondition}
	}
	return items
}

func (s *Service) Begin(ctx context.Context, id, digest, token string) (View, error) {
	path, err := s.journal.path(id)
	if err != nil {
		return View{}, err
	}
	_, fileErr := os.Lstat(path)
	_, pendingErr := os.Lstat(path + ".pending")
	if fileErr != nil && !errors.Is(fileErr, os.ErrNotExist) {
		return View{}, fileErr
	}
	if pendingErr != nil && !errors.Is(pendingErr, os.ErrNotExist) {
		return View{}, pendingErr
	}
	if fileErr == nil || pendingErr == nil {
		existing, err := s.journal.Read(id)
		if err != nil {
			return View{}, err
		}
		if len(existing.Plans) == 0 || existing.Plans[0].Digest != digest {
			return View{}, ErrReused
		}
		return s.view(existing), nil
	}
	p, receipt, err := s.checkedReview(ctx, digest, token)
	if err != nil {
		return View{}, err
	}
	if p.Plan.Request.Operation != "" {
		return View{}, errors.New("a remaining plan must be resumed")
	}
	if err = s.save(p); err != nil {
		return View{}, err
	}
	choices, _ := json.Marshal(p.Plan.Request.Choices)
	r, err := s.journal.Begin(Record{ID: id, Kind: p.Plan.Request.Kind, Target: p.Plan.Environment.Target, Admission: p.Plan.Environment.Admission, Workspace: p.Plan.Environment.Workspace, Name: p.Plan.Request.Name, CreateFolder: p.Plan.Request.CreateFolder, Template: &TemplateReference{ID: p.Plan.TemplateID, Revision: p.Plan.TemplateRevision, Digest: p.Plan.TemplateDigest, Origin: append(json.RawMessage{}, p.Plan.Request.Origin...)}, ConfirmedBy: "person", PlanDigest: digest, Plans: []Confirmation{{Digest: digest, Receipt: receipt, At: time.Now().UTC(), Choices: choices}}, Items: itemsForPlan(p.Plan)})
	if err != nil {
		return View{}, err
	}
	pkg, err := decodePackage(p.Package)
	if err != nil {
		return View{}, err
	}
	r, err = (Runner{Journal: s.journal, Apply: s.apply(p.Plan)}).Run(ctx, r.ID, p.Plan, pkg)
	return s.view(r), err
}

func (s *Service) apply(p Plan) func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error) {
	return func(ctx context.Context, r Record, item PlannedItem, pkg *workspaces.TemplatePackage) (StepResult, error) {
		if item.Kind == "file" || item.Kind == "directory" {
			return ApplyLocal(ctx, p.Environment.Root, item, pkg)
		}
		if s.ports.Apply == nil {
			return StepResult{}, errors.New("workspace execution is unavailable")
		}
		return s.ports.Apply(ctx, r, item, pkg)
	}
}

func (s *Service) actionToken(r Record, kind string) string {
	m := hmac.New(sha256.New, s.key)
	fmt.Fprintf(m, "%s\x00%d\x00%s", r.ID, r.Rev, kind)
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Service) view(r Record) View {
	v := View{Record: r, Actions: []Action{}}
	unsettled := false
	for _, item := range r.Items {
		if item.Kind == "role" && item.Role != nil {
			if v.Roles == nil {
				v.Roles = map[string]RoleReceipt{}
			}
			v.Roles[item.ID] = *item.Role.clone()
		}
		if s.unsettled(r, item) {
			unsettled = true
			v.Actions = append(v.Actions, Action{Kind: "settle", Token: s.actionToken(r, "settle:"+item.ID), Item: item.ID, Resolutions: []string{"use-chat", "not-made", "leave-out"}})
		}
		switch item.State {
		case "succeeded":
			v.Summary.Done++
		case "unknown":
			v.Summary.Unknown++
		case "declined", "skipped":
			v.Summary.Declined++
		default:
			v.Summary.NotDone++
		}
	}
	if r.State == "running" || r.State == "needs-attention" {
		v.Actions = append(v.Actions, Action{Kind: "stop", Token: s.actionToken(r, "stop")})
	}
	// Resume is absent while a chat step waits for the person to settle it.
	if !unsettled && (r.State == "stopped" || r.State == "needs-attention" || r.State == "running" && !s.executing(r.ID)) {
		v.Actions = append(v.Actions, Action{Kind: "resume", Token: s.actionToken(r, "resume")})
	}
	return v
}

// executing observes the same OS lease Runner owns, without guessing from a
// record's age. Failure to inspect the lease is conservatively treated as busy.
func (s *Service) executing(id string) bool {
	if _, err := s.journal.path(id); err != nil {
		return true
	}
	f, err := os.OpenFile(filepath.Join(s.journal.Dir, id+".execution.lock"), os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	defer f.Close()
	locked, err := filelock.TryLock(f)
	if err != nil || !locked {
		return true
	}
	_ = filelock.Unlock(f)
	return false
}

func (s *Service) Resume(ctx context.Context, id, digest, token string) (View, error) {
	var out Record
	var chosen savedPlan
	resumed := false
	if _, err := s.journal.path(id); err != nil {
		return View{}, err
	}
	err := statefile.WithLock(filepath.Join(s.journal.Dir, id+".execution"), func() error {
		current, err := s.journal.Read(id)
		if err != nil {
			return err
		}
		if current.PlanDigest == digest && len(current.Plans) > 1 {
			out = current
			return nil
		}
		if current.State == "finished" {
			return ErrStale
		}
		if current.State == "stopping" {
			return ErrBusy
		}
		p, receipt, err := s.checkedReview(ctx, digest, token)
		if err != nil {
			return err
		}
		if p.Plan.Request.Operation != id || p.Plan.OperationRevision != current.Rev {
			return ErrStale
		}
		old, err := s.load(current.PlanDigest)
		if err != nil {
			return err
		}
		pkg, err := decodePackage(old.Package)
		if err != nil {
			return err
		}
		if len(old.Plan.Items) != len(current.Items) {
			return errors.New("the recorded item list is invalid")
		}
		states := make(map[string]Item, len(current.Items))
		for i, item := range current.Items {
			if item.State == "running" || item.State == "unknown" {
				var result StepResult
				if item.Kind == "file" || item.Kind == "directory" {
					result, err = ReconcileLocal(ctx, old.Plan.Environment.Root, old.Plan.Items[i])
				} else if s.ports.Reconcile != nil {
					result, err = s.ports.Reconcile(ctx, current, old.Plan.Items[i], pkg)
				} else {
					result.State = "unknown"
				}
				if err != nil || result.State != "pending" && result.State != "succeeded" {
					result = StepResult{State: "unknown", Code: "unknown_outcome", Reason: "The previous result could not be established."}
				}
				item.State = result.State
				item.Resource = result.Resource
				item.Code = result.Code
				item.Reason = result.Reason
				if result.Role != nil {
					item.Role = result.Role.clone()
				}
				if result.Workspace != "" {
					if current.Workspace != "" && current.Workspace != result.Workspace {
						return errors.New("the recovered workspace identity conflicts with the record")
					}
					current.Workspace = result.Workspace
				}
			}
			states[item.ID] = item
		}
		next := itemsForPlan(p.Plan)
		for i, item := range p.Plan.Items {
			previous, ok := states[item.ID]
			if !ok {
				continue
			}
			// A chat that exists stays the role's chat; the next attempt
			// places it instead of asking for another one.
			if previous.Role != nil && previous.Role.Chat != "" {
				next[i].Role = previous.Role.clone()
			}
			switch previous.State {
			case "succeeded", "declined", "skipped":
				next[i] = previous
			case "unknown":
				if item.Kind == "file" && (item.Action == "keep" || item.Action == "skip") {
					next[i].State = "declined"
					next[i].Code = "previous_outcome_unknown"
					next[i].Reason = "The previous outcome is unknown; the person declined the remaining file write."
				} else {
					return errors.New("unknown_outcome")
				}
			}
			if previous.State != "succeeded" && previous.State != "declined" && previous.State != "skipped" {
				next[i].Attempts = append([]ItemAttempt(nil), previous.Attempts...)
				next[i].Attempts = append(next[i].Attempts, ItemAttempt{PlanRevision: previous.PlanRevision, Key: previous.Key, Precondition: previous.Precondition, State: previous.State, Resource: previous.Resource, Code: previous.Code, Reason: previous.Reason, Allocation: previous.Allocation})
			}
			next[i].PlanRevision = len(current.Plans) + 1
		}
		if err = s.save(p); err != nil {
			return err
		}
		choices, _ := json.Marshal(p.Plan.Request.Choices)
		out, err = s.journal.Change(id, current.Rev, func(r *Record) error {
			r.Workspace = current.Workspace
			r.Admission = p.Plan.Environment.Admission
			r.CreateFolder = p.Plan.Request.CreateFolder
			r.PlanDigest = digest
			r.Plans = append(r.Plans, Confirmation{Digest: digest, Receipt: receipt, At: time.Now().UTC(), Choices: choices})
			r.Items = next
			r.State = "running"
			r.Finished = nil
			return nil
		})
		chosen = p
		resumed = err == nil
		return err
	})
	if err != nil {
		return View{}, err
	}
	if !resumed || out.State == "finished" {
		return s.view(out), nil
	}
	pkg, err := decodePackage(chosen.Package)
	if err != nil {
		return View{}, err
	}
	out, err = (Runner{Journal: s.journal, Apply: s.apply(chosen.Plan)}).Run(ctx, id, chosen.Plan, pkg)
	return s.view(out), err
}

func (s *Service) Read(id string) (View, error)         { r, err := s.journal.Read(id); return s.view(r), err }
func (s *Service) List(target string) ([]Record, error) { return s.journal.List(target) }

func (s *Service) Stop(ctx context.Context, id, token string) (View, error) {
	r, err := s.journal.Read(id)
	if err != nil {
		return View{}, err
	}
	if r.State == "stopped" || r.State == "finished" {
		return s.view(r), nil
	}
	if !hmac.Equal([]byte(token), []byte(s.actionToken(r, "stop"))) {
		return View{}, ErrStale
	}
	_, err = s.journal.Change(id, r.Rev, func(r *Record) error { r.State = "stopping"; return nil })
	if err != nil {
		return View{}, err
	}
	err = statefile.WithLock(filepath.Join(s.journal.Dir, id+".execution"), func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		latest, err := s.journal.Read(id)
		if err != nil {
			return err
		}
		if latest.State == "stopped" || latest.State == "finished" {
			r = latest
			return nil
		}
		r, err = s.journal.Change(id, latest.Rev, func(r *Record) error {
			for i := range r.Items {
				if r.Items[i].State == "running" {
					r.Items[i].State = "unknown"
					r.Items[i].Code = "unknown_outcome"
					r.Items[i].Reason = "Execution ended without a confirmed receipt."
				}
			}
			r.State = "stopped"
			return nil
		})
		return err
	})
	return s.view(r), err
}
