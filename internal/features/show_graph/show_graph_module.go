package show_graph

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
	graphqlrepository "github.com/bidirekt/bidirekt/internal/repository/protocols/graphql"
)

func RegisterAPI(kernel *components.Components, contracts *repository.ContractRepository) {
	apiHandler := NewShowGraphApiHandler(newShowGraphUseCase(kernel, contracts))
	kernel.Server.Get("/api/show-graph", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, contracts *repository.ContractRepository) {
	uiHandler := NewShowGraphUiHandler(newShowGraphUseCase(kernel, contracts))
	kernel.Server.Get("/graphs/:name", uiHandler.Handle)
}

func newShowGraphUseCase(kernel *components.Components, contracts *repository.ContractRepository) *ShowGraphUseCase {
	return NewShowGraphUseCase(
		graphqlrepository.NewGraphLoader(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
		contracts,
	)
}
