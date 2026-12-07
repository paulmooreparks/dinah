package workspaceops

import (
	"context"
	"errors"
	"path/filepath"

	"studio/internal/statefile"
	"studio/internal/workspaces"
)

// StepResult contains only host-classified outcomes. Native error text must not
// enter the operation record, since providers may include credentials in it.
//
// A step may return State "failed" only with a Code, and only when it has
// proof that it made nothing that a retry could duplicate; any other outcome
// that is not "succeeded" is recorded as unknown.
type StepResult struct {
	State      string
	Resource   string
	Workspace  string
	Code       string
	Reason     string
	Role       *RoleReceipt
	NotApplied []NotApplied
}

type Runner struct {
	Journal Journal
	Apply   func(context.Context, Record, PlannedItem, *workspaces.TemplatePackage) (StepResult, error)
}

// Run serializes execution for one operation across processes. Stop changes
// admission through the separate journal lock, so an in-flight step may finish
// its receipt while the next step remains prohibited.
func (r Runner) Run(ctx context.Context, id string, p Plan, pkg *workspaces.TemplatePackage) (Record, error) {
	var out Record
	digest, err := planDigest(p)
	if err != nil || digest != p.Digest {
		return out, errors.New("the plan digest is invalid")
	}
	if _, err := r.Journal.path(id); err != nil {
		return out, err
	}
	err = statefile.WithLock(filepath.Join(r.Journal.Dir, id+".execution"), func() error {
		current, err := r.Journal.Read(id)
		if err != nil {
			return err
		}
		if current.PlanDigest != p.Digest || len(current.Plans) == 0 {
			return errors.New("the operation has no matching personal confirmation")
		}
		confirmed := current.Plans[len(current.Plans)-1]
		if confirmed.Digest != p.Digest || confirmed.Receipt == "" {
			return errors.New("the operation has no matching personal confirmation")
		}
		if r.Apply == nil {
			return errors.New("the operation has no execution adapter")
		}
		for {
			current, err = r.Journal.Read(id)
			if err != nil {
				return err
			}
			if current.State == "stopping" {
				out, err = r.Journal.Change(id, current.Rev, func(saved *Record) error { saved.State = "stopped"; return nil })
				return err
			}
			if current.State != "running" {
				out = current
				return nil
			}
			if err := ctx.Err(); err != nil {
				out, err = r.Journal.Change(id, current.Rev, func(saved *Record) error { saved.State = "stopped"; return nil })
				return err
			}
			index := -1
			for n, item := range current.Items {
				switch item.State {
				case "running", "unknown", "failed":
					out, err = r.Journal.Change(id, current.Rev, func(saved *Record) error { saved.State = "needs-attention"; return nil })
					return err
				case "pending":
					index = n
				}
				if index >= 0 {
					break
				}
			}
			if index < 0 {
				out, err = r.Journal.Change(id, current.Rev, func(saved *Record) error { saved.State = "finished"; return nil })
				return err
			}
			if index >= len(p.Items) || current.Items[index].ID != p.Items[index].ID || current.Items[index].Kind != p.Items[index].Kind || current.Items[index].Key != p.Items[index].Key {
				return errors.New("the plan does not match the durable item intent")
			}
			item := p.Items[index]
			if item.Code != "" {
				out, err = r.Journal.Change(id, current.Rev, func(saved *Record) error {
					saved.Items[index].State = "failed"
					saved.Items[index].Code = item.Code
					saved.Items[index].Reason = item.Reason
					saved.State = "needs-attention"
					return nil
				})
				return err
			}
			if item.Action == "skip" || item.Action == "keep" {
				_, err = r.Journal.Change(id, current.Rev, func(saved *Record) error {
					saved.Items[index].State = "declined"
					if item.Reason != "" {
						saved.Items[index].Reason = item.Reason
					}
					return nil
				})
				if errors.Is(err, ErrStale) {
					continue
				}
				if err != nil {
					return err
				}
				continue
			}
			intent, err := r.Journal.Change(id, current.Rev, func(saved *Record) error {
				if saved.State != "running" {
					return ErrStale
				}
				saved.Items[index].State = "running"
				return nil
			})
			if errors.Is(err, ErrStale) {
				continue
			}
			if err != nil {
				return err
			}
			result, applyErr := r.Apply(ctx, intent, item, pkg)
			if applyErr != nil || (result.State != "succeeded" && (result.State != "failed" || result.Code == "")) {
				result = StepResult{State: "unknown", Code: "unknown_outcome", Reason: "The step did not return a confirmed outcome. Reconciliation is required before retrying."}
			}
			// Stop may have advanced the revision while Apply ran. Only the item
			// receipt is retried; the native step is never dispatched again here.
			for {
				latest, err := r.Journal.Read(id)
				if err != nil {
					return err
				}
				if latest.Items[index].State != "running" {
					return errors.New("the in-flight item changed before its receipt")
				}
				_, err = r.Journal.Change(id, latest.Rev, func(saved *Record) error {
					saved.Items[index].State = result.State
					saved.Items[index].Resource = result.Resource
					saved.Items[index].Code = result.Code
					saved.Items[index].Reason = result.Reason
					if result.Role != nil {
						saved.Items[index].Role = result.Role.clone()
					}
					if result.NotApplied != nil {
						saved.Items[index].NotApplied = append([]NotApplied(nil), result.NotApplied...)
					}
					if result.Workspace != "" {
						saved.Workspace = result.Workspace
					}
					if (result.State == "unknown" || result.State == "failed") && saved.State != "stopping" {
						saved.State = "needs-attention"
					}
					return nil
				})
				if errors.Is(err, ErrStale) {
					continue
				}
				if err != nil {
					return err
				}
				break
			}
		}
	})
	return out, err
}
