package list_participant_checks

import (
	"github.com/bidirekt/broker/internal/components"
	"github.com/bidirekt/broker/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	participantChecksRepository := repository.NewParticipantChecksRepository(kernel.Pool, links)
	useCase := NewListParticipantChecksUseCase(participantChecksRepository, repository.NewCompatibilityRepository(kernel.Pool))
	uiHandler := NewListParticipantChecksUiHandler(useCase)
	kernel.Server.Get("/participants/:name/checks", uiHandler.Handle)
}
