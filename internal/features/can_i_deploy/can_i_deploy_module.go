package can_i_deploy

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, protocols repository.Protocols, hooks []compatibility_checker.ProtocolHooks) {
	contractRepository := repository.NewContractRepository(kernel.Pool, protocols)
	participantRepository := repository.NewParticipantRepository(kernel.Pool)
	compatibilityRepository := repository.NewCompatibilityRepository(kernel.Pool)
	compatibilityChecker := compatibility_checker.NewCompatibilityChecker(compatibilityRepository, hooks)
	environmentRepository := repository.NewEnvironmentRepository(kernel.Pool)

	useCase := NewCanIDeployUseCase(
		contractRepository,
		environmentRepository,
		compatibilityRepository,
		compatibilityChecker,
		participantRepository,
	)

	apiHandler := NewCanIDeployApiHandler(useCase)
	kernel.Server.Post("/api/can-i-deploy", apiHandler.Handle)
}
