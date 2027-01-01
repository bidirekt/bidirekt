package validate_contract

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/contracts/contractfiles"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(
	kernel *components.Components,
	interpreter *contractfiles.Interpreter,
	protocols repository.Protocols,
	hooks []compatibility_checker.ProtocolHooks,
	reportReader *breakreport.Reader,
	violationReporter *violationreport.Reporter,
) {
	contractRepository := repository.NewContractRepository(kernel.Databases, protocols)
	deploymentRepository := repository.NewDeploymentRepository(kernel.Databases)
	environmentRepository := repository.NewEnvironmentRepository(kernel.Databases)
	participantRepository := repository.NewParticipantRepository(kernel.Databases)
	compatibilityChecker := compatibility_checker.NewCompatibilityChecker(localFilesHaveNoVerdict{}, hooks)

	useCase := NewValidateContractUseCase(
		interpreter,
		contractRepository,
		deploymentRepository,
		environmentRepository,
		participantRepository,
		compatibilityChecker,
		reportReader,
	)
	apiHandler := NewValidateContractApiHandler(useCase, violationReporter)
	kernel.Server.Post("/api/contracts/validate", apiHandler.Handle)
}

type localFilesHaveNoVerdict struct{}

func (this localFilesHaveNoVerdict) GetVerdict(context.Context, int64, int64) (*model.CompatibilityVerdict, bool) {
	return nil, false
}
