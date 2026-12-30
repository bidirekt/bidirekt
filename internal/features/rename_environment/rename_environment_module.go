package rename_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewRenameEnvironmentApiHandler(newRenameEnvironmentUseCase(kernel))
	kernel.Server.Get("/api/show-environment-rename", apiHandler.ShowRename)
	kernel.Server.Post("/api/environments/rename", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewRenameEnvironmentUiHandler(newRenameEnvironmentUseCase(kernel), kernel.SessionKeeper)
	kernel.Server.Get("/environments/:id/rename", uiHandler.ShowForm)
	kernel.Server.Post("/environments/:id/rename/confirm", uiHandler.ShowConfirmation)
	kernel.Server.Post("/environments/:id/rename", uiHandler.Handle)
}

func newRenameEnvironmentUseCase(kernel *components.Components) *RenameEnvironmentUseCase {
	return NewRenameEnvironmentUseCase(repository.NewEnvironmentRepository(kernel.Databases), repository.NewEnvironmentPageRepository(kernel.Databases))
}
