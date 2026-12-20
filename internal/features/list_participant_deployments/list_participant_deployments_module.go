package list_participant_deployments

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, links []repository.Links) {
	apiHandler := NewListParticipantDeploymentsApiHandler(newListParticipantDeploymentsUseCase(kernel, links))
	kernel.Server.Get("/api/list-participant-deployments", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, links []repository.Links) {
	uiHandler := NewListParticipantDeploymentsUiHandler(newListParticipantDeploymentsUseCase(kernel, links))
	kernel.Server.Get("/participants/:name/deployments", uiHandler.Handle)
}

func newListParticipantDeploymentsUseCase(kernel *components.Components, links []repository.Links) *ListParticipantDeploymentsUseCase {
	return NewListParticipantDeploymentsUseCase(
		repository.NewParticipantDeploymentsRepository(kernel.Databases, links),
		repository.NewEnvironmentRepository(kernel.Databases),
	)
}
