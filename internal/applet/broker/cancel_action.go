package broker

import (
	_ "embed"
	"studio/internal/layout"
)

//go:embed cancel_action.go
var ActionCancellationSource []byte

// CancelActionOwner cancels a revoked action's active work without affecting
// the owner's other applets. Admission must be serialized by the caller.
func (b *Broker) CancelActionOwner(workspace, kind, owner, action string) {
	b.mu.Lock()
	var pending []*execution
	for _, ex := range b.active {
		if ex.action == action && ex.ownerKind == kind && ex.owner == owner && layout.SamePath(ex.workspace, workspace) {
			pending = append(pending, ex)
		}
	}
	b.mu.Unlock()
	for _, ex := range pending {
		ex.cancel()
	}
}

// CancelAndJoinAction is used after host admission is revoked. It does not hold
// broker locks while cancelled work releases its resources and saves its result.
func (b *Broker) CancelAndJoinAction(action string) {
	b.mu.Lock()
	var pending []*execution
	for _, ex := range b.active {
		if ex.action == action {
			pending = append(pending, ex)
		}
	}
	b.mu.Unlock()
	for _, ex := range pending {
		ex.cancel()
	}
	for _, ex := range pending {
		<-ex.done
	}
}
