package rename_participant

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, reservedNames []repository.ReservedNames) {
	useCase := NewRenameParticipantUseCase(repository.NewParticipantRepository(kernel.Databases), reservedNames)
	apiHandler := NewRenameParticipantApiHandler(useCase)
	kernel.Server.Post("/api/rename-participant", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, reservedNames []repository.ReservedNames) {
	useCase := NewRenameParticipantUseCase(repository.NewParticipantRepository(kernel.Databases), reservedNames)
	uiHandler := NewRenameParticipantUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/participants/:name/rename", uiHandler.ShowForm)
	kernel.Server.Post("/participants/:name/rename/confirm", uiHandler.ShowConfirmation)
	kernel.Server.Post("/participants/:name/rename", uiHandler.Handle)
}
