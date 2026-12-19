package show_compatibility

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, reportReader *breakreport.Reader) {
	useCase := NewShowCompatibilityUseCase(
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
		repository.NewCompatibilityRepository(kernel.Databases),
		reportReader,
	)
	uiHandler := NewShowCompatibilityUiHandler(useCase)
	kernel.Server.Get("/compatibility", uiHandler.Handle)
}
