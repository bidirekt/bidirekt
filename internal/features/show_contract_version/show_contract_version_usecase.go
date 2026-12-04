package show_contract_version

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ShowContractVersionStatus int

const (
	ContractVersionFound ShowContractVersionStatus = iota
	ContractVersionNotFound
)

type ShowContractVersionInput struct {
	ParticipantName string
	Version         string
}

type ShowContractVersionOutput struct {
	Status          ShowContractVersionStatus
	ContractVersion *model.ContractVersion
	States          []model.VersionState
	Breaking        map[int64]model.BlockingCounterparts
}

type ShowContractVersionUseCase struct {
	contractVersionPageRepository *repository.ContractVersionPageRepository
	versionStateRepository        *repository.VersionStateRepository
	compatibilityRepository       *repository.CompatibilityRepository
}

func NewShowContractVersionUseCase(
	contractVersionPageRepository *repository.ContractVersionPageRepository,
	versionStateRepository *repository.VersionStateRepository,
	compatibilityRepository *repository.CompatibilityRepository,
) *ShowContractVersionUseCase {
	return &ShowContractVersionUseCase{
		contractVersionPageRepository: contractVersionPageRepository,
		versionStateRepository:        versionStateRepository,
		compatibilityRepository:       compatibilityRepository,
	}
}

func (this *ShowContractVersionUseCase) Execute(ctx context.Context, input ShowContractVersionInput) ShowContractVersionOutput {
	contractVersion, found := this.contractVersionPageRepository.FindContractVersion(ctx, input.ParticipantName, input.Version)
	if !found {
		return ShowContractVersionOutput{Status: ContractVersionNotFound}
	}

	states := this.versionStateRepository.ListVersionStates(ctx, contractVersion.ParticipantID, contractVersion.Version)

	return ShowContractVersionOutput{
		Status:          ContractVersionFound,
		ContractVersion: contractVersion,
		States:          states,
		Breaking:        this.breakingOf(ctx, states),
	}
}

func (this *ShowContractVersionUseCase) breakingOf(ctx context.Context, states []model.VersionState) map[int64]model.BlockingCounterparts {
	var blockedIDs []int64
	for _, state := range states {
		if state.ToVersionPageState() == model.VersionBlocked {
			blockedIDs = append(blockedIDs, state.LatestCheck.ID)
		}
	}

	return this.compatibilityRepository.ListBreakingCounterparts(ctx, blockedIDs)
}
