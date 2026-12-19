package create_participant

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, reservedNames []repository.ReservedNames) {
	useCase := NewCreateParticipantUseCase(repository.NewParticipantRepository(kernel.Databases), reservedNames)
	apiHandler := NewCreateParticipantApiHandler(useCase)
	kernel.Server.Post("/api/participants", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, reservedNames []repository.ReservedNames) {
	useCase := NewCreateParticipantUseCase(repository.NewParticipantRepository(kernel.Databases), reservedNames)
	uiHandler := NewCreateParticipantUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get(participantPathPrefix+newParticipantSegment, uiHandler.ShowForm)
	kernel.Server.Post(participantPathPrefix+newParticipantSegment, uiHandler.Create)
}
