package show_check

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, reportReader *breakreport.Reader, links []repository.Links) {
	compatibilityRepository := repository.NewCompatibilityRepository(kernel.Pool)
	useCase := NewShowCheckUseCase(compatibilityRepository, reportReader, repository.NewProtocolLinks(kernel.Pool, links))
	uiHandler := NewShowCheckUiHandler(useCase, reportReader.SectionFiles())
	kernel.Server.Get("/checks/:id", uiHandler.Handle)
}
