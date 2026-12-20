package show_overview

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewShowOverviewApiHandler(newShowOverviewUseCase(kernel))
	kernel.Server.Get("/api/show-overview", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewShowOverviewUiHandler(newShowOverviewUseCase(kernel))
	kernel.Server.Get("/", uiHandler.Handle)
}

func newShowOverviewUseCase(kernel *components.Components) *ShowOverviewUseCase {
	return NewShowOverviewUseCase(
		repository.NewOverviewRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
}
