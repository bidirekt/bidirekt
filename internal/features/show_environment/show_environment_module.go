package show_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewShowEnvironmentApiHandler(newShowEnvironmentUseCase(kernel))
	kernel.Server.Get("/api/show-environment", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewShowEnvironmentUiHandler(newShowEnvironmentUseCase(kernel))
	kernel.Server.Get("/environments/:id", uiHandler.Handle)
}

func newShowEnvironmentUseCase(kernel *components.Components) *ShowEnvironmentUseCase {
	return NewShowEnvironmentUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentPageRepository(kernel.Databases),
	)
}
