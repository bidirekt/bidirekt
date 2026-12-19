package list_environments

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	environmentRepository := repository.NewEnvironmentRepository(kernel.Databases)
	useCase := NewListEnvironmentsUseCase(environmentRepository)
	apiHandler := NewListEnvironmentsApiHandler(useCase)
	kernel.Server.Get("/api/environments", apiHandler.Handle)
}
