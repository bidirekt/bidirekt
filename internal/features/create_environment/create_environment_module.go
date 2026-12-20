package create_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	useCase := NewCreateEnvironmentUseCase(repository.NewEnvironmentRepository(kernel.Databases))
	apiHandler := NewCreateEnvironmentApiHandler(useCase)
	kernel.Server.Post("/api/environments", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	useCase := NewCreateEnvironmentUseCase(repository.NewEnvironmentRepository(kernel.Databases))
	uiHandler := NewCreateEnvironmentUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/environments/new-environment", uiHandler.ShowForm)
	kernel.Server.Post("/environments/new-environment", uiHandler.Create)
}
