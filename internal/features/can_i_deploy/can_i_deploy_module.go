package can_i_deploy

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, protocols repository.Protocols, hooks []compatibility_checker.ProtocolHooks, reportReader *breakreport.Reader) {
	contractRepository := repository.NewContractRepository(kernel.Databases, protocols)
	participantRepository := repository.NewParticipantRepository(kernel.Databases)
	compatibilityRepository := repository.NewCompatibilityRepository(kernel.Databases)
	compatibilityChecker := compatibility_checker.NewCompatibilityChecker(compatibilityRepository, hooks)
	environmentRepository := repository.NewEnvironmentRepository(kernel.Databases)

	useCase := NewCanIDeployUseCase(
		contractRepository,
		environmentRepository,
		compatibilityRepository,
		compatibilityChecker,
		participantRepository,
		repository.NewDecommissionRepository(kernel.Databases),
		reportReader,
	)

	apiHandler := NewCanIDeployApiHandler(useCase)
	kernel.Server.Post("/api/can-i-deploy", apiHandler.Handle)
}
