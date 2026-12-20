package rename_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	useCase := NewRenameEnvironmentUseCase(repository.NewEnvironmentRepository(kernel.Databases))
	apiHandler := NewRenameEnvironmentApiHandler(useCase)
	kernel.Server.Post("/api/environments/rename", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	useCase := NewRenameEnvironmentUseCase(repository.NewEnvironmentRepository(kernel.Databases))
	uiHandler := NewRenameEnvironmentUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/environments/:id/rename", uiHandler.ShowForm)
	kernel.Server.Post("/environments/:id/rename", uiHandler.RenameEnvironment)
}
