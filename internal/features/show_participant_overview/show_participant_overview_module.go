package show_participant_overview

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	useCase := NewShowParticipantOverviewUseCase(
		repository.NewParticipantOverviewRepository(kernel.Pool, links),
		repository.NewVersionStateRepository(kernel.Pool),
		repository.NewCompatibilityRepository(kernel.Pool),
		repository.NewProtocolLinks(kernel.Pool, links),
	)
	uiHandler := NewShowParticipantOverviewUiHandler(useCase)
	kernel.Server.Get("/participants/:name", uiHandler.Handle)
}
