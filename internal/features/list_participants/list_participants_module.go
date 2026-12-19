package list_participants

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	participantRepository := repository.NewParticipantRepository(kernel.Databases)
	useCase := NewListParticipantsUseCase(participantRepository)
	apiHandler := NewListParticipantsApiHandler(useCase)
	kernel.Server.Get("/api/participants", apiHandler.Handle)
}
