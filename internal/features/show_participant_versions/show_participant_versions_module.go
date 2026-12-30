package show_participant_versions

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, links []repository.Links) {
	apiHandler := NewShowParticipantVersionsApiHandler(newShowParticipantVersionsUseCase(kernel, links))
	kernel.Server.Get("/api/show-participant-versions", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, links []repository.Links) {
	uiHandler := NewShowParticipantVersionsUiHandler(newShowParticipantVersionsUseCase(kernel, links))
	kernel.Server.Get("/participants/:name/versions", uiHandler.Handle)
}

func newShowParticipantVersionsUseCase(kernel *components.Components, links []repository.Links) *ShowParticipantVersionsUseCase {
	return NewShowParticipantVersionsUseCase(
		repository.NewParticipantHeaderRepository(kernel.Databases, links),
		repository.NewParticipantVersionsRepository(kernel.Databases),
	)
}
