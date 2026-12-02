package list_environment_deployments

import (
	"context"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
)

type ListEnvironmentDeploymentsStatus int

const (
	DeploymentsListed ListEnvironmentDeploymentsStatus = iota
	EnvironmentNotFound
)

type ListEnvironmentDeploymentsInput struct {
	EnvironmentID int64
	Name          string
	Page          int64
}

type ListEnvironmentDeploymentsOutput struct {
	Status      ListEnvironmentDeploymentsStatus
	Header      *model.EnvironmentHeader
	Blocked     int
	Deployments []model.Deployment
	Total       int
}

type ListEnvironmentDeploymentsUseCase struct {
	environmentHeaderRepository      *repository.EnvironmentHeaderRepository
	versionStateRepository           *repository.VersionStateRepository
	environmentDeploymentsRepository *repository.EnvironmentDeploymentsRepository
}

func NewListEnvironmentDeploymentsUseCase(
	environmentHeaderRepository *repository.EnvironmentHeaderRepository,
	versionStateRepository *repository.VersionStateRepository,
	environmentDeploymentsRepository *repository.EnvironmentDeploymentsRepository,
) *ListEnvironmentDeploymentsUseCase {
	return &ListEnvironmentDeploymentsUseCase{
		environmentHeaderRepository:      environmentHeaderRepository,
		versionStateRepository:           versionStateRepository,
		environmentDeploymentsRepository: environmentDeploymentsRepository,
	}
}

func (this *ListEnvironmentDeploymentsUseCase) Execute(
	ctx context.Context,
	input ListEnvironmentDeploymentsInput,
) ListEnvironmentDeploymentsOutput {
	header, found := this.environmentHeaderRepository.Find(ctx, input.EnvironmentID)
	if !found {
		return ListEnvironmentDeploymentsOutput{Status: EnvironmentNotFound}
	}

	deployments, total := this.environmentDeploymentsRepository.List(
		ctx, header.Environment.ID, input.Name, pages.PageSize, pages.Offset(input.Page),
	)

	return ListEnvironmentDeploymentsOutput{
		Status:      DeploymentsListed,
		Header:      header,
		Blocked:     blockedIn(this.versionStateRepository.ListNewestVersionStates(ctx), header.Environment.ID),
		Deployments: deployments,
		Total:       total,
	}
}

func blockedIn(states []model.VersionState, environmentID int64) int {
	blocked := 0
	for _, state := range states {
		if state.Environment.ID == environmentID && state.ToCellState() == model.CellBlocked {
			blocked++
		}
	}

	return blocked
}
