package main

import (
	"context"
	"errors"

	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

// ValidateWorkspaceTemplate observes only the supplied package. It creates no
// operation review, target observation or authority token.
func (a *App) ValidateWorkspaceTemplate(data []byte) (workspaces.TemplateValidation, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	result, err := workspaces.ValidateTemplate(ctx, data)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return result, err
	}
	if err != nil {
		var limit *workspaces.TemplateLimitError
		if errors.As(err, &limit) {
			return result, &workspaceops.Problem{Code: limit.Code, Reason: limit.Reason}
		}
		return result, workspaceops.PublicError(&workspaceops.Problem{Code: "invalid_package", Reason: err.Error()})
	}
	return result, nil
}
