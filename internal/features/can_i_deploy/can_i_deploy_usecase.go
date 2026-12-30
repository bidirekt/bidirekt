package can_i_deploy

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/guregu/null"
)

type CanIDeployStatus int

const (
	ContractChecked CanIDeployStatus = iota
	ParticipantNotFound
	ContractNotFound
	EnvironmentNotFound
	ParticipantDecommissioned
	ParticipantDecommissionedInEnvironment
)

type CanIDeployInput struct {
	Participant string
	Version     string
	Environment string
}

type CanIDeployOutput struct {
	Status     CanIDeployStatus
	Deployable bool
	Results    map[string]compatibility_checker.Hierarchical
}

type CanIDeployUseCase struct {
	contractRepository      *repository.ContractRepository
	environmentRepository   *repository.EnvironmentRepository
	compatibilityRepository *repository.CompatibilityRepository
	compatibilityChecker    *compatibility_checker.CompatibilityChecker
	participantRepository   *repository.ParticipantRepository
	decommissionRepository  *repository.DecommissionRepository
}

func NewCanIDeployUseCase(
	contractRepository *repository.ContractRepository,
	environmentRepository *repository.EnvironmentRepository,
	compatibilityRepository *repository.CompatibilityRepository,
	compatibilityChecker *compatibility_checker.CompatibilityChecker,
	participantRepository *repository.ParticipantRepository,
	decommissionRepository *repository.DecommissionRepository,
) *CanIDeployUseCase {
	return &CanIDeployUseCase{
		contractRepository:      contractRepository,
		environmentRepository:   environmentRepository,
		compatibilityRepository: compatibilityRepository,
		compatibilityChecker:    compatibilityChecker,
		participantRepository:   participantRepository,
		decommissionRepository:  decommissionRepository,
	}
}

func (this *CanIDeployUseCase) Execute(ctx context.Context, input CanIDeployInput) CanIDeployOutput {
	participant, exists := this.participantRepository.FindByName(ctx, input.Participant)
	if !exists {
		return CanIDeployOutput{Status: ParticipantNotFound}
	}

	if participant.Decommissioned {
		return CanIDeployOutput{Status: ParticipantDecommissioned}
	}

	contract, exists := this.contractRepository.GetContractByNameAndVersion(ctx, participant.Name, input.Version)
	if !exists {
		return CanIDeployOutput{Status: ContractNotFound}
	}

	environment, exists := this.environmentRepository.FindByName(ctx, input.Environment)
	if !exists {
		return CanIDeployOutput{Status: EnvironmentNotFound}
	}

	if this.decommissionRepository.IsDecommissionedIn(ctx, participant.ID, environment.ID) {
		return CanIDeployOutput{Status: ParticipantDecommissionedInEnvironment}
	}

	counterparts := this.contractRepository.LoadCounterparts(ctx, contract, environment.ID)

	compatibilityReport := this.compatibilityChecker.Check(ctx, contract, environment, counterparts)

	deployable := compatibilityReport.Deployable()

	if !this.recordCheck(ctx, contract, environment, deployable, compatibilityReport) {
		return CanIDeployOutput{Status: EnvironmentNotFound}
	}

	return CanIDeployOutput{
		Status:     ContractChecked,
		Deployable: deployable,
		Results:    compatibilityReport.Hierarchical,
	}
}

func (this *CanIDeployUseCase) recordCheck(
	ctx context.Context,
	contract *model.PersistedContract,
	environment *model.Environment,
	deployable bool,
	report *compatibility_checker.ContractCompatibilityReport,
) (environmentFound bool) {
	storedReport, err := json.Marshal(report.Hierarchical)
	if err != nil {
		panic(fmt.Errorf("error encoding compatibility check report: %w", err))
	}

	check := &model.CompatibilityCheck{
		Participant: model.NewHistoryParticipant(contract.ParticipantID, contract.ParticipantName),
		ContractID:  null.IntFrom(contract.ID),
		Version:     contract.Version,
		Environment: model.NewHistoryEnvironment(environment.ID, environment.Name),
		Deployable:  deployable,
		Report:      storedReport,
	}

	results := make([]model.CompatibilityCheckResult, 0, len(report.Results))
	breaksByPair := make(map[[2]int64][]model.VerdictBreak)

	for counterpartName, item := range report.Results {
		counterpart := item.Counterpart

		result := model.CompatibilityCheckResult{
			CounterpartName:    counterpartName,
			CounterpartVersion: counterpart.Version(),
			Deployable:         item.Deployable,
			Role:               counterpart.Role,
		}

		if counterpart.ParticipantID > 0 {
			result.CounterpartParticipantID = null.IntFrom(counterpart.ParticipantID)
		}

		if counterpart.ContractID > 0 {
			contractIDOne, contractIDTwo := model.OrderContractPair(contract.ID, counterpart.ContractID)
			pair := [2]int64{contractIDOne, contractIDTwo}

			result.VerdictContractIDOne = null.IntFrom(contractIDOne)
			result.VerdictContractIDTwo = null.IntFrom(contractIDTwo)

			// A cached verdict is already stored: only the pairs compared in this call become facts.
			if !item.VerdictCached {
				verdictBreaks := compatibility_checker.ToVerdictBreaks(item)
				if breaks, exists := breaksByPair[pair]; exists {
					verdictBreaks = append(breaks, verdictBreaks...)
				}

				breaksByPair[pair] = verdictBreaks
			}
		}

		results = append(results, result)
	}

	newVerdicts := make([]model.CompatibilityVerdict, 0, len(breaksByPair))
	for pair, breaks := range breaksByPair {
		newVerdicts = append(newVerdicts, model.CompatibilityVerdict{
			ContractIDOne: pair[0],
			ContractIDTwo: pair[1],
			Breaks:        breaks,
		})
	}

	return this.compatibilityRepository.RecordCheck(ctx, check, results, newVerdicts)
}
