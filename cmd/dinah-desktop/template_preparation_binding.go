package main

import (
	"context"
	"crypto/rand"
	"errors"

	"studio/internal/services"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
)

type templatePreparationOwner struct {
	service      *templateprep.Service
	registration string
	planning     *workspaceops.PlanningBinding
}

func (o *templatePreparationOwner) CloseAdmission() {
	o.service.CloseConsumerAdmission(o.registration)
	o.planning.CloseAdmission()
}

func (o *templatePreparationOwner) Shutdown(ctx context.Context) error {
	o.CloseAdmission()
	return errors.Join(o.service.CloseConsumer(ctx, o.registration), o.planning.Shutdown(ctx))
}

func (a *App) bindTemplatePreparation(name string) (services.PreparationPorts, services.PreparationOwner, error) {
	service := a.preparationService()
	a.templatePreparation.mu.Lock()
	defer a.templatePreparation.mu.Unlock()
	if a.templatePreparation.closed || name == "" || a.templatePreparation.bindings[name] != nil {
		return services.PreparationPorts{}, nil, workspaceops.ErrNotAuthorized
	}
	registration := "preparation_" + rand.Text()
	files, err := service.RegisterConsumer(registration)
	if err != nil {
		return services.PreparationPorts{}, nil, err
	}
	planning := workspaceops.NewPlanningBinding(a.workspaceOperationContext(false), a.planWorkspaceOperation)
	owner := &templatePreparationOwner{service: service, registration: registration, planning: planning}
	a.templatePreparation.bindings[name] = owner
	return services.PreparationPorts{Files: files, Planning: planning.Port(), Roles: preparationRoles{a}, Judge: preparationJudge{a}}, owner, nil
}

// The trusted whole-page bridge selects an existing host-created registration.
// A service name does not authenticate a pane or page automation.
func (a *App) ConfirmWorkspaceTemplateFileRead(in templateprep.ConfirmWorkspaceTemplateFileReadRequest) (templateprep.WorkspaceTemplateFileReadGrant, error) {
	service := a.preparationService()
	a.templatePreparation.mu.Lock()
	owner := a.templatePreparation.bindings[in.Consumer]
	a.templatePreparation.mu.Unlock()
	if owner == nil {
		return templateprep.WorkspaceTemplateFileReadGrant{}, workspaceops.ErrNotAuthorized
	}
	in.Consumer = owner.registration
	grant, err := service.ConfirmForRegistration(a.workspaceOperationContext(false), owner.registration, in)
	return grant, preparationPublicError(err)
}

func (a *App) BeginWorkspaceTemplateFileRead(in templateprep.BeginWorkspaceTemplateFileReadRequest) (templateprep.WorkspaceTemplateFileReadSession, error) {
	result, err := a.preparationService().BeginForPage(a.workspaceOperationContext(false), in)
	return result, preparationPublicError(err)
}

func (a *App) ReadWorkspaceTemplateFiles(token string, in templateprep.ReadWorkspaceTemplateFilesRequest) (templateprep.ReadWorkspaceTemplateFilesResult, error) {
	result, err := a.preparationService().ReadForPage(a.workspaceOperationContext(false), token, in)
	return result, preparationPublicError(err)
}
