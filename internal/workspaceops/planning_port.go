package workspaceops

import "context"

// PlanningPort exposes review creation without execution or confirmation authority.
type PlanningPort interface {
	PlanWorkspaceOperation(context.Context, PlanRequest, []byte) (Review, error)
}
