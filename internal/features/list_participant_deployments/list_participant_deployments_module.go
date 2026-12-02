package list_participant_deployments

import (
	"github.com/bidirekt/broker/internal/components"
	"github.com/bidirekt/broker/internal/repository"
)

func Register(kernel *components.Components, links []repository.Links) {
	participantDeploymentsRepository := repository.NewParticipantDeploymentsRepository(kernel.Pool, links)
	useCase := NewListParticipantDeploymentsUseCase(participantDeploymentsRepository, repository.NewEnvironmentRepository(kernel.Pool))
	uiHandler := NewListParticipantDeploymentsUiHandler(useCase)
	kernel.Server.Get("/participants/:name/deployments", uiHandler.Handle)
}
