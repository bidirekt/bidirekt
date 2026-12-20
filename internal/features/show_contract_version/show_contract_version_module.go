package show_contract_version

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	useCase := NewShowContractVersionUseCase(
		repository.NewContractVersionPageRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
	)
	uiHandler := NewShowContractVersionUiHandler(useCase)
	kernel.Server.Get("/participants/:name/versions/:version", uiHandler.Handle)
}
