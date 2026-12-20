package list_environment_checks

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewListEnvironmentChecksUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentChecksRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
	uiHandler := NewListEnvironmentChecksUiHandler(useCase)
	kernel.Server.Get("/environments/:id/checks", uiHandler.Handle)
}
