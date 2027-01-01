package publish_contract

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/contractfiles"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components, interpreter *contractfiles.Interpreter, protocols repository.Protocols, violationReporter *violationreport.Reporter) {
	contractRepository := repository.NewContractRepository(kernel.Databases, protocols)
	participantRepository := repository.NewParticipantRepository(kernel.Databases)
	useCase := NewPublishContractUseCase(interpreter, contractRepository, participantRepository)
	apiHandler := NewPublishContractApiHandler(useCase, violationReporter)
	kernel.Server.Post("/api/contracts", apiHandler.Handle)
}
