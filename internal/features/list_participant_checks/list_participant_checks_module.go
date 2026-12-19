package list_participant_checks

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	participantChecksRepository := repository.NewParticipantChecksRepository(kernel.Databases, links)
	useCase := NewListParticipantChecksUseCase(participantChecksRepository, repository.NewCompatibilityRepository(kernel.Databases))
	uiHandler := NewListParticipantChecksUiHandler(useCase)
	kernel.Server.Get("/participants/:name/checks", uiHandler.Handle)
}
