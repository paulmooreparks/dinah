package workspaceops

import (
	"errors"
	"os"
)

// Problem exposes a stable refusal code to Go callers. The page bridge carries
// the same code at the start of the error text.
type Problem struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

func (p *Problem) Error() string { return p.Code + ": " + p.Reason }

// PublicError preserves classified refusals and classifies local host errors.
// Native step errors never reach this path; Runner records their outcome as
// unknown without retaining provider error text.
func PublicError(err error) error {
	if err == nil {
		return nil
	}
	var problem *Problem
	if errors.As(err, &problem) {
		return problem
	}
	if errors.Is(err, os.ErrNotExist) {
		return &Problem{Code: "operation_not_found", Reason: "The requested operation state is unavailable."}
	}
	return &Problem{Code: "operation_unavailable", Reason: err.Error()}
}
