package delete_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewDeleteEnvironmentApiHandler(newDeleteEnvironmentUseCase(kernel))
	kernel.Server.Get("/api/show-environment-deletion", apiHandler.ShowDeletion)
	kernel.Server.Post("/api/delete-environment", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewDeleteEnvironmentUiHandler(newDeleteEnvironmentUseCase(kernel), kernel.SessionKeeper)
	kernel.Server.Get("/environments/:id/delete", uiHandler.ShowConfirmation)
	kernel.Server.Post("/environments/:id/delete", uiHandler.Handle)
}

func newDeleteEnvironmentUseCase(kernel *components.Components) *DeleteEnvironmentUseCase {
	return NewDeleteEnvironmentUseCase(
		repository.NewEnvironmentRepository(kernel.Databases),
		repository.NewEnvironmentHeaderRepository(kernel.Databases),
		repository.NewEnvironmentPageRepository(kernel.Databases),
	)
}
