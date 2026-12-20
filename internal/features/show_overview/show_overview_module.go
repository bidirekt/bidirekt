package show_overview

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewShowOverviewUseCase(
		repository.NewOverviewRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
	uiHandler := NewShowOverviewUiHandler(useCase)
	kernel.Server.Get("/", uiHandler.Handle)
}
