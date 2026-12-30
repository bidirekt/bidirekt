package show_publication

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewShowPublicationApiHandler(newShowPublicationUseCase(kernel))
	kernel.Server.Get("/api/show-publication", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewShowPublicationUiHandler(newShowPublicationUseCase(kernel))
	kernel.Server.Get("/publications/:id", uiHandler.Handle)
}

func newShowPublicationUseCase(kernel *components.Components) *ShowPublicationUseCase {
	return NewShowPublicationUseCase(repository.NewContractVersionPageRepository(kernel.Databases))
}
