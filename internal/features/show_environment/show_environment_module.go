package show_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewShowEnvironmentUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentPageRepository(kernel.Databases),
	)
	uiHandler := NewShowEnvironmentUiHandler(useCase)
	kernel.Server.Get("/environments/:id", uiHandler.Handle)
}
