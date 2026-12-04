package record_deployment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	participantRepository := repository.NewParticipantRepository(kernel.Pool)
	environmentRepository := repository.NewEnvironmentRepository(kernel.Pool)
	deploymentRepository := repository.NewDeploymentRepository(kernel.Pool)
	useCase := NewRecordDeploymentUseCase(deploymentRepository, participantRepository, environmentRepository)
	apiHandler := NewRecordDeploymentApiHandler(useCase)
	kernel.Server.Post("/api/deployments", apiHandler.Handle)
}
