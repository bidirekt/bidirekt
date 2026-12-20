package list_environment_checks

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewListEnvironmentChecksApiHandler(newListEnvironmentChecksUseCase(kernel))
	kernel.Server.Get("/api/list-environment-checks", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewListEnvironmentChecksUiHandler(newListEnvironmentChecksUseCase(kernel))
	kernel.Server.Get("/environments/:id/checks", uiHandler.Handle)
}

func newListEnvironmentChecksUseCase(kernel *components.Components) *ListEnvironmentChecksUseCase {
	return NewListEnvironmentChecksUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentChecksRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
}
