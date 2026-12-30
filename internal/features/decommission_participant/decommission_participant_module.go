package decommission_participant

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/contracts/participant_usage"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, hooks []compatibility_checker.ProtocolHooks) {
	decommissionHandler := NewDecommissionParticipantApiHandler(newDecommissionParticipantUseCase(kernel, hooks))
	kernel.Server.Get("/api/show-participant-decommission", decommissionHandler.ShowDecommission)
	kernel.Server.Post("/api/decommission-participant", decommissionHandler.Handle)

	reactivateHandler := NewReactivateParticipantApiHandler(newReactivateParticipantUseCase(kernel))
	kernel.Server.Post("/api/reactivate-participant", reactivateHandler.Handle)
}

func RegisterPages(kernel *components.Components, hooks []compatibility_checker.ProtocolHooks) {
	decommissionHandler := NewDecommissionParticipantUiHandler(newDecommissionParticipantUseCase(kernel, hooks), kernel.SessionKeeper)
	kernel.Server.Get("/participants/:name/environments/:id/decommission", decommissionHandler.ShowConfirmation)
	kernel.Server.Post("/participants/:name/environments/:id/decommission", decommissionHandler.Handle)

	reactivateHandler := NewReactivateParticipantUiHandler(newReactivateParticipantUseCase(kernel), kernel.SessionKeeper)
	kernel.Server.Get("/participants/:name/decommissions/:id/reactivate", reactivateHandler.ShowConfirmation)
	kernel.Server.Post("/participants/:name/decommissions/:id/reactivate", reactivateHandler.Handle)
}

func newDecommissionParticipantUseCase(kernel *components.Components, hooks []compatibility_checker.ProtocolHooks) *DecommissionParticipantUseCase {
	return NewDecommissionParticipantUseCase(
		repository.NewParticipantRepository(kernel.Databases),
		repository.NewEnvironmentRepository(kernel.Databases),
		repository.NewDeploymentRepository(kernel.Databases),
		repository.NewDecommissionRepository(kernel.Databases),
		participant_usage.NewParticipantUsage(
			repository.NewParticipantDependentsRepository(kernel.Databases),
			compatibility_checker.NewCompatibilityChecker(repository.NewCompatibilityRepository(kernel.Databases), hooks),
		),
	)
}

func newReactivateParticipantUseCase(kernel *components.Components) *ReactivateParticipantUseCase {
	return NewReactivateParticipantUseCase(
		repository.NewParticipantRepository(kernel.Databases),
		repository.NewDecommissionRepository(kernel.Databases),
	)
}
