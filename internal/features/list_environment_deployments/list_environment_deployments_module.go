package list_environment_deployments

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewListEnvironmentDeploymentsApiHandler(newListEnvironmentDeploymentsUseCase(kernel))
	kernel.Server.Get("/api/list-environment-deployments", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewListEnvironmentDeploymentsUiHandler(newListEnvironmentDeploymentsUseCase(kernel))
	kernel.Server.Get("/environments/:id/deployments", uiHandler.Handle)
}

func newListEnvironmentDeploymentsUseCase(kernel *components.Components) *ListEnvironmentDeploymentsUseCase {
	return NewListEnvironmentDeploymentsUseCase(
		repository.NewEnvironmentHeaderRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentDeploymentsRepository(kernel.Databases),
	)
}
