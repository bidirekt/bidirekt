package delete_participant

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/contracts/participant_usage"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, hooks []compatibility_checker.ProtocolHooks, links []repository.Links) {
	apiHandler := NewDeleteParticipantApiHandler(newDeleteParticipantUseCase(kernel, hooks, links))
	kernel.Server.Get("/api/show-participant-deletion", apiHandler.ShowDeletion)
	kernel.Server.Post("/api/delete-participant", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, hooks []compatibility_checker.ProtocolHooks, links []repository.Links) {
	uiHandler := NewDeleteParticipantUiHandler(newDeleteParticipantUseCase(kernel, hooks, links), kernel.SessionKeeper)
	kernel.Server.Get("/participants/:name/delete", uiHandler.ShowConfirmation)
	kernel.Server.Post("/participants/:name/delete", uiHandler.Handle)
}

func newDeleteParticipantUseCase(
	kernel *components.Components,
	hooks []compatibility_checker.ProtocolHooks,
	links []repository.Links,
) *DeleteParticipantUseCase {
	return NewDeleteParticipantUseCase(
		repository.NewParticipantRepository(kernel.Databases),
		repository.NewParticipantHeaderRepository(kernel.Databases, links),
		participant_usage.NewParticipantUsage(
			repository.NewParticipantDependentsRepository(kernel.Databases),
			compatibility_checker.NewCompatibilityChecker(repository.NewCompatibilityRepository(kernel.Databases), hooks),
		),
		repository.NewVersionStateRepository(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
	)
}
