package show_participant_versions

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	participantVersionsRepository := repository.NewParticipantVersionsRepository(kernel.Databases, links)
	useCase := NewShowParticipantVersionsUseCase(participantVersionsRepository)
	uiHandler := NewShowParticipantVersionsUiHandler(useCase)
	kernel.Server.Get("/participants/:name/versions", uiHandler.Handle)
}
