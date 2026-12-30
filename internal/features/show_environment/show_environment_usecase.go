package show_environment

import (
	"context"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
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
	Running []model.RunningParticipant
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
		ctx, header.Environment.ID, strings.ToLower(input.Name), pages.PageSize, pages.Offset(input.Page),
	)

	return ShowEnvironmentOutput{
		Status:  EnvironmentFound,
		Header:  header,
		Blocked: blocked(this.versionStateRepository.ListNewestVersionStatesIn(ctx, header.Environment.ID)),
		Running: running,
		Total:   total,
	}
}

func blocked(states []model.VersionState) int {
	count := 0
	for _, state := range states {
		if state.ToCellState() == model.CellBlocked {
			count++
		}
	}

	return count
}
