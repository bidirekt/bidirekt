package create_participant

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, reservedNames []repository.ReservedNames) {
	participantRepository := repository.NewParticipantRepository(kernel.Databases)
	useCase := NewCreateParticipantUseCase(participantRepository, reservedNames)
	apiHandler := NewCreateParticipantApiHandler(useCase)
	uiHandler := NewCreateParticipantUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Post("/api/participants", apiHandler.Handle)
	kernel.Server.Get(participantPathPrefix+newParticipantSegment, uiHandler.ShowForm)
	kernel.Server.Post(participantPathPrefix+newParticipantSegment, uiHandler.Create)
}
