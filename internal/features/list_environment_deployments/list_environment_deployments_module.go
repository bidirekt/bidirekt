package list_environment_deployments

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewListEnvironmentDeploymentsUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentDeploymentsRepository(kernel.Databases),
	)
	uiHandler := NewListEnvironmentDeploymentsUiHandler(useCase)
	kernel.Server.Get("/environments/:id/deployments", uiHandler.Handle)
}
