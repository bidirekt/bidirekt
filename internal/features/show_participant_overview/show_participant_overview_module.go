package show_participant_overview

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	useCase := NewShowParticipantOverviewUseCase(
		repository.NewParticipantOverviewRepository(kernel.Databases, links),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
		repository.NewProtocolLinks(kernel.Databases, links),
	)
	uiHandler := NewShowParticipantOverviewUiHandler(useCase)
	kernel.Server.Get("/participants/:name", uiHandler.Handle)
}
