package list_environment_checks

import (
	"github.com/bidirekt/broker/internal/components"
	"github.com/bidirekt/broker/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewListEnvironmentChecksUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Pool),
		repository.NewVersionStateRepository(kernel.Pool),
		repository.NewEnvironmentChecksRepository(kernel.Pool),
		repository.NewCompatibilityRepository(kernel.Pool),
	)
	uiHandler := NewListEnvironmentChecksUiHandler(useCase)
	kernel.Server.Get("/environments/:id/checks", uiHandler.Handle)
}
