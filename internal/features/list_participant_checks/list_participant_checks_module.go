package list_participant_checks

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, links []repository.Links) {
	apiHandler := NewListParticipantChecksApiHandler(newListParticipantChecksUseCase(kernel, links))
	kernel.Server.Get("/api/list-participant-checks", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, links []repository.Links) {
	uiHandler := NewListParticipantChecksUiHandler(newListParticipantChecksUseCase(kernel, links))
	kernel.Server.Get("/participants/:name/checks", uiHandler.Handle)
}

func newListParticipantChecksUseCase(kernel *components.Components, links []repository.Links) *ListParticipantChecksUseCase {
	return NewListParticipantChecksUseCase(
		repository.NewParticipantHeaderRepository(kernel.Databases, links),
		repository.NewParticipantChecksRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
}
