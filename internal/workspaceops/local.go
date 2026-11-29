package workspaceops

import (
	"context"
	"errors"
	"path"

	"studio/internal/resource/localfs"
	"studio/internal/workspaces"
)

// ApplyLocal revalidates the destination immediately before each contained
// write. CreateFile uses exclusive creation; text replacement uses the existing
// revision-checked resource writer. Reconciliation is separate from dispatch.
func ApplyLocal(ctx context.Context, root string, item PlannedItem, pkg *workspaces.TemplatePackage) (StepResult, error) {
	f := localfs.Folder{Root: root}
	if _, err := workspaces.TemplatePath(item.Key); err != nil {
		return StepResult{}, err
	}
	before, err := f.Inspect(ctx, item.Key)
	if err != nil {
		return StepResult{}, err
	}
	success := StepResult{State: "succeeded", Resource: item.Key}
	if item.Kind == "directory" {
		if !before.Missing && !before.Directory {
			return StepResult{}, errors.New("directory precondition changed")
		}
		if err = f.MakeFolder(ctx, item.Key, true); err != nil {
			return StepResult{}, err
		}
		return success, nil
	}
	if item.Kind != "file" || pkg == nil {
		return StepResult{}, errors.New("this is not a local stock-file step")
	}
	data, err := pkg.File(item.ID)
	if err != nil {
		return StepResult{}, err
	}
	switch item.Action {
	case "same":
		if before.Missing || before.Directory || before.Revision != item.Desired {
			return StepResult{}, errors.New("stock-file precondition changed")
		}
	case "create":
		if !before.Missing {
			return StepResult{}, errors.New("stock-file destination is no longer absent")
		}
		if parent := path.Dir(item.Key); parent != "." {
			if err = f.MakeFolder(ctx, parent, true); err != nil {
				return StepResult{}, err
			}
		}
		if err = f.CreateFile(item.Key, data); err != nil {
			return StepResult{}, err
		}
	case "replace":
		if before.Missing || !before.Text || before.Directory || before.Revision != item.Expected {
			return StepResult{}, errors.New("stock-file replacement precondition changed")
		}
		if _, err = f.WriteText(ctx, item.Key, item.Expected, string(data)); err != nil {
			return StepResult{}, err
		}
	default:
		return StepResult{}, errors.New("the local step has no supported write action")
	}
	return success, nil
}

// ReconcileLocal settles only positive directory existence or the intended file
// hash. An absent path can be retried; a different file remains unknown until the
// person confirms a newly planned conflict choice.
func ReconcileLocal(ctx context.Context, root string, item PlannedItem) (StepResult, error) {
	if _, err := workspaces.TemplatePath(item.Key); err != nil {
		return StepResult{}, err
	}
	v, err := (localfs.Folder{Root: root}).Inspect(ctx, item.Key)
	if err != nil {
		return StepResult{}, err
	}
	if v.Missing {
		return StepResult{State: "pending"}, nil
	}
	if item.Kind == "directory" && v.Directory || item.Kind == "file" && !v.Directory && v.Revision == item.Desired {
		return StepResult{State: "succeeded", Resource: item.Key}, nil
	}
	return StepResult{State: "unknown", Code: "unknown_outcome", Reason: "The destination does not prove the intended result."}, nil
}
