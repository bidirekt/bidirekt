package show_check

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, reportReader *breakreport.Reader, links []repository.Links) {
	apiHandler := NewShowCheckApiHandler(newShowCheckUseCase(kernel, reportReader, links))
	kernel.Server.Get("/api/show-check", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, reportReader *breakreport.Reader, links []repository.Links) {
	uiHandler := NewShowCheckUiHandler(newShowCheckUseCase(kernel, reportReader, links), reportReader.SectionFiles())
	kernel.Server.Get("/checks/:id", uiHandler.Handle)
}

func newShowCheckUseCase(kernel *components.Components, reportReader *breakreport.Reader, links []repository.Links) *ShowCheckUseCase {
	return NewShowCheckUseCase(repository.NewCompatibilityRepository(kernel.Databases), reportReader, repository.NewProtocolLinks(kernel.Databases, links))
}
