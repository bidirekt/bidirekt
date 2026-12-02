package list_participant_pages

import (
	"github.com/bidirekt/broker/internal/components"
	"github.com/bidirekt/broker/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	participantListingRepository := repository.NewParticipantListingRepository(kernel.Pool, links)
	useCase := NewListParticipantPagesUseCase(participantListingRepository)
	uiHandler := NewListParticipantPagesUiHandler(useCase)
	kernel.Server.Get("/participants", uiHandler.Handle)
}
