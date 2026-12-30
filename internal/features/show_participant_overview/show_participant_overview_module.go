package show_participant_overview

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, links []repository.Links) {
	apiHandler := NewShowParticipantOverviewApiHandler(newShowParticipantOverviewUseCase(kernel, links))
	kernel.Server.Get("/api/show-participant-overview", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, links []repository.Links) {
	uiHandler := NewShowParticipantOverviewUiHandler(newShowParticipantOverviewUseCase(kernel, links))
	kernel.Server.Get("/participants/:name", uiHandler.Handle)
}

func newShowParticipantOverviewUseCase(kernel *components.Components, links []repository.Links) *ShowParticipantOverviewUseCase {
	return NewShowParticipantOverviewUseCase(
		repository.NewParticipantHeaderRepository(kernel.Databases, links),
		repository.NewParticipantOverviewRepository(kernel.Databases, links),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewDecommissionRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
		repository.NewProtocolLinks(kernel.Databases, links),
	)
}
