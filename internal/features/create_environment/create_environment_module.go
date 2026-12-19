package create_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	environmentRepository := repository.NewEnvironmentRepository(kernel.Databases)
	useCase := NewCreateEnvironmentUseCase(environmentRepository)
	apiHandler := NewCreateEnvironmentApiHandler(useCase)
	uiHandler := NewCreateEnvironmentUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Post("/api/environments", apiHandler.Handle)
	kernel.Server.Get("/environments/new-environment", uiHandler.ShowForm)
	kernel.Server.Post("/environments/new-environment", uiHandler.Create)
}
