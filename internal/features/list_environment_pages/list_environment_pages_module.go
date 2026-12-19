package list_environment_pages

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	environmentListingRepository := repository.NewEnvironmentListingRepository(kernel.Databases)
	useCase := NewListEnvironmentPagesUseCase(environmentListingRepository)
	uiHandler := NewListEnvironmentPagesUiHandler(useCase)
	kernel.Server.Get("/environments", uiHandler.Handle)
}
