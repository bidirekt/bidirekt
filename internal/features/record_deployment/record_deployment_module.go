package record_deployment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	participantRepository := repository.NewParticipantRepository(kernel.Databases)
	environmentRepository := repository.NewEnvironmentRepository(kernel.Databases)
	deploymentRepository := repository.NewDeploymentRepository(kernel.Databases)
	useCase := NewRecordDeploymentUseCase(deploymentRepository, participantRepository, environmentRepository)
	apiHandler := NewRecordDeploymentApiHandler(useCase)
	kernel.Server.Post("/api/deployments", apiHandler.Handle)
}
