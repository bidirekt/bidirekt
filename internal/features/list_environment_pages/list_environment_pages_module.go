package list_environment_pages

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewListEnvironmentPagesApiHandler(newListEnvironmentPagesUseCase(kernel))
	kernel.Server.Get("/api/list-environment-pages", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewListEnvironmentPagesUiHandler(newListEnvironmentPagesUseCase(kernel))
	kernel.Server.Get("/environments", uiHandler.Handle)
}

func newListEnvironmentPagesUseCase(kernel *components.Components) *ListEnvironmentPagesUseCase {
	return NewListEnvironmentPagesUseCase(repository.NewEnvironmentListingRepository(kernel.Databases))
}
