package list_environment_deployments

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewListEnvironmentDeploymentsUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Pool),
		repository.NewVersionStateRepository(kernel.Pool),
		repository.NewEnvironmentDeploymentsRepository(kernel.Pool),
	)
	uiHandler := NewListEnvironmentDeploymentsUiHandler(useCase)
	kernel.Server.Get("/environments/:id/deployments", uiHandler.Handle)
}
