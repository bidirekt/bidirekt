package list_activity

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewListActivityApiHandler(newListActivityUseCase(kernel))
	kernel.Server.Get("/api/list-activity", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewListActivityUiHandler(newListActivityUseCase(kernel))
	kernel.Server.Get("/activity", uiHandler.Handle)
}

func newListActivityUseCase(kernel *components.Components) *ListActivityUseCase {
	return NewListActivityUseCase(
		repository.NewActivityRepository(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
}
