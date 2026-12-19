package show_compatibility

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, reportReader *breakreport.Reader) {
	apiHandler := NewShowCompatibilityApiHandler(newShowCompatibilityUseCase(kernel, reportReader))
	kernel.Server.Get("/api/show-compatibility", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, reportReader *breakreport.Reader) {
	uiHandler := NewShowCompatibilityUiHandler(newShowCompatibilityUseCase(kernel, reportReader))
	kernel.Server.Get("/compatibility", uiHandler.Handle)
}

func newShowCompatibilityUseCase(kernel *components.Components, reportReader *breakreport.Reader) *ShowCompatibilityUseCase {
	return NewShowCompatibilityUseCase(
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
		reportReader,
	)
}
