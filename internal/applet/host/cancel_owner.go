package host

import (
	_ "embed"
	"errors"
)

//go:embed cancel_owner.go
var ActionOwnerSource []byte

// CancelKnown reaches retained broker generations without creating a broker.
func (s *Service) CancelKnown(workspace, kind, owner, id string) error {
	var errs []error
	for _, b := range s.snapshot() {
		errs = append(errs, b.Cancel(workspace, kind, owner, id))
	}
	return errors.Join(errs...)
}

// CancelOwner cancels work in every retained broker generation without
// creating a registry, connection or broker merely to revoke an owner.
func (s *Service) CancelOwner(workspace, kind, owner string) {
	for _, b := range s.snapshot() {
		b.CancelOwner(workspace, kind, owner)
	}
}

func (s *Service) CancelActionOwner(workspace, kind, owner, action string) {
	for _, b := range s.snapshot() {
		b.CancelActionOwner(workspace, kind, owner, action)
	}
}

// CancelAndJoinAction reaches every retained execution generation after the
// caller has revoked channel admission. No service lock covers worker cleanup.
func (s *Service) CancelAndJoinAction(action string) {
	for _, b := range s.snapshot() {
		b.CancelAndJoinAction(action)
	}
}
