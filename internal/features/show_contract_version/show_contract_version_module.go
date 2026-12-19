package show_contract_version

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewShowContractVersionApiHandler(newShowContractVersionUseCase(kernel))
	kernel.Server.Get("/api/show-contract-version", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewShowContractVersionUiHandler(newShowContractVersionUseCase(kernel))
	kernel.Server.Get("/participants/:name/versions/:version", uiHandler.Handle)
}

func newShowContractVersionUseCase(kernel *components.Components) *ShowContractVersionUseCase {
	return NewShowContractVersionUseCase(
		repository.NewContractVersionPageRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
}
