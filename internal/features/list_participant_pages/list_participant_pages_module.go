package list_participant_pages

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	participantListingRepository := repository.NewParticipantListingRepository(kernel.Databases, links)
	useCase := NewListParticipantPagesUseCase(participantListingRepository)
	uiHandler := NewListParticipantPagesUiHandler(useCase)
	kernel.Server.Get("/participants", uiHandler.Handle)
}
