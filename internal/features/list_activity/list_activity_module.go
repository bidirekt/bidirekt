package list_activity

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewListActivityUseCase(
		repository.NewActivityRepository(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
	uiHandler := NewListActivityUiHandler(useCase)
	kernel.Server.Get("/activity", uiHandler.Handle)
}
