package list_participant_deployments

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	participantDeploymentsRepository := repository.NewParticipantDeploymentsRepository(kernel.Databases, links)
	useCase := NewListParticipantDeploymentsUseCase(participantDeploymentsRepository, repository.NewEnvironmentRepository(kernel.Databases))
	uiHandler := NewListParticipantDeploymentsUiHandler(useCase)
	kernel.Server.Get("/participants/:name/deployments", uiHandler.Handle)
}
