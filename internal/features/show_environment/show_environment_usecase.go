package show_environment

import (
	"context"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
)

type ShowEnvironmentStatus int

const (
	EnvironmentFound ShowEnvironmentStatus = iota
	EnvironmentNotFound
)

type ShowEnvironmentInput struct {
	EnvironmentID int64
	Name          string
	Page          int64
}

type ShowEnvironmentOutput struct {
	Status  ShowEnvironmentStatus
	Header  *model.EnvironmentHeader
	Blocked int
	Running []model.Deployment
	Total   int
}

type ShowEnvironmentUseCase struct {
	environmentHeaderRepository *repository.EnvironmentHeaderRepository
	versionStateRepository      *repository.VersionStateRepository
	environmentPageRepository   *repository.EnvironmentPageRepository
}

func NewShowEnvironmentUseCase(
	environmentHeaderRepository *repository.EnvironmentHeaderRepository,
	versionStateRepository *repository.VersionStateRepository,
	environmentPageRepository *repository.EnvironmentPageRepository,
) *ShowEnvironmentUseCase {
	return &ShowEnvironmentUseCase{
		environmentHeaderRepository: environmentHeaderRepository,
		versionStateRepository:      versionStateRepository,
		environmentPageRepository:   environmentPageRepository,
	}
}

func (this *ShowEnvironmentUseCase) Execute(ctx context.Context, input ShowEnvironmentInput) ShowEnvironmentOutput {
	header, found := this.environmentHeaderRepository.Find(ctx, input.EnvironmentID)
	if !found {
		return ShowEnvironmentOutput{Status: EnvironmentNotFound}
	}

	running, total := this.environmentPageRepository.ListRunning(
		ctx, header.Environment.ID, input.Name, pages.PageSize, pages.Offset(input.Page),
	)

	return ShowEnvironmentOutput{
		Status:  EnvironmentFound,
		Header:  header,
		Blocked: blockedIn(this.versionStateRepository.ListNewestVersionStates(ctx), header.Environment.ID),
		Running: running,
		Total:   total,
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
