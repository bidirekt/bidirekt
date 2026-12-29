package delete_participant

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, hooks []compatibility_checker.ProtocolHooks, links []repository.Links) {
	apiHandler := NewDeleteParticipantApiHandler(newDeleteParticipantUseCase(kernel, hooks, links))
	kernel.Server.Get("/api/show-participant-deletion", apiHandler.ShowDeletion)
	kernel.Server.Post("/api/delete-participant", apiHandler.Handle)
}

func newDeleteParticipantUseCase(
	kernel *components.Components,
	hooks []compatibility_checker.ProtocolHooks,
	links []repository.Links,
) *DeleteParticipantUseCase {
	return NewDeleteParticipantUseCase(
		repository.NewParticipantRepository(kernel.Databases),
		repository.NewParticipantOverviewRepository(kernel.Databases, links),
		repository.NewParticipantDeletionRepository(kernel.Databases),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
		compatibility_checker.NewCompatibilityChecker(repository.NewCompatibilityRepository(kernel.Databases), hooks),
	)
}
