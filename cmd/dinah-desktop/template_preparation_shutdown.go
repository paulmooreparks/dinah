package main

import "context"

func (a *App) closeTemplatePreparationAdmission() {
	a.templatePreparation.mu.Lock()
	a.templatePreparation.closed = true
	service := a.templatePreparation.service
	owners := make([]*templatePreparationOwner, 0, len(a.templatePreparation.bindings))
	for _, owner := range a.templatePreparation.bindings {
		owners = append(owners, owner)
	}
	a.templatePreparation.mu.Unlock()
	if service != nil {
		service.CloseAdmission()
	}
	for _, owner := range owners {
		owner.CloseAdmission()
	}
}

func (a *App) joinTemplatePreparation(ctx context.Context) error {
	a.templatePreparation.mu.Lock()
	service := a.templatePreparation.service
	a.templatePreparation.mu.Unlock()
	if service != nil {
		return service.Shutdown(ctx)
	}
	return nil
}
