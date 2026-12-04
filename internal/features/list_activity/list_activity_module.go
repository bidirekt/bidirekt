package list_activity

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewListActivityUseCase(
		repository.NewActivityRepository(kernel.Pool),
		repository.NewEnvironmentRepository(kernel.Pool),
		repository.NewCompatibilityRepository(kernel.Pool),
	)
	uiHandler := NewListActivityUiHandler(useCase)
	kernel.Server.Get("/activity", uiHandler.Handle)
}
