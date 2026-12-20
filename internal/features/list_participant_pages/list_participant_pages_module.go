package list_participant_pages

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, links []repository.Links) {
	apiHandler := NewListParticipantPagesApiHandler(newListParticipantPagesUseCase(kernel, links))
	kernel.Server.Get("/api/list-participant-pages", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, links []repository.Links) {
	uiHandler := NewListParticipantPagesUiHandler(newListParticipantPagesUseCase(kernel, links))
	kernel.Server.Get("/participants", uiHandler.Handle)
}

func newListParticipantPagesUseCase(kernel *components.Components, links []repository.Links) *ListParticipantPagesUseCase {
	return NewListParticipantPagesUseCase(repository.NewParticipantListingRepository(kernel.Databases, links))
}
