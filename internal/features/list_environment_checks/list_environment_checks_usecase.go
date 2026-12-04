package list_environment_checks

import (
	"context"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ListEnvironmentChecksStatus int

const (
	EnvironmentChecksListed ListEnvironmentChecksStatus = iota
	EnvironmentNotFound
)

type Tab string

const (
	TabAll     Tab = "all"
	TabBlocked Tab = "blocked"
)

var tabs = []Tab{TabAll, TabBlocked}

type ListEnvironmentChecksInput struct {
	EnvironmentID int64
	Tab           Tab
	Name          string
	Page          int64
}

type ListEnvironmentChecksOutput struct {
	Status  ListEnvironmentChecksStatus
	Header  *model.EnvironmentHeader
	Blocked int
	Checks  []ListedCheck
	Total   int
}

type ListedCheck struct {
	Check    model.CompatibilityCheck
	Breaking model.BlockingCounterparts
}

type ListEnvironmentChecksUseCase struct {
	environmentHeaderRepository *repository.EnvironmentHeaderRepository
	versionStateRepository      *repository.VersionStateRepository
	environmentChecksRepository *repository.EnvironmentChecksRepository
	compatibilityRepository     *repository.CompatibilityRepository
}

func NewListEnvironmentChecksUseCase(
	environmentHeaderRepository *repository.EnvironmentHeaderRepository,
	versionStateRepository *repository.VersionStateRepository,
	environmentChecksRepository *repository.EnvironmentChecksRepository,
	compatibilityRepository *repository.CompatibilityRepository,
) *ListEnvironmentChecksUseCase {
	return &ListEnvironmentChecksUseCase{
		environmentHeaderRepository: environmentHeaderRepository,
		versionStateRepository:      versionStateRepository,
		environmentChecksRepository: environmentChecksRepository,
		compatibilityRepository:     compatibilityRepository,
	}
}

func (this *ListEnvironmentChecksUseCase) Execute(ctx context.Context, input ListEnvironmentChecksInput) ListEnvironmentChecksOutput {
	header, found := this.environmentHeaderRepository.Find(ctx, input.EnvironmentID)
	if !found {
		return ListEnvironmentChecksOutput{Status: EnvironmentNotFound}
	}

	checks, total := this.environmentChecksRepository.ListChecks(
		ctx, header.Environment.ID, input.Tab == TabBlocked, strings.ToLower(input.Name), pages.PageSize, pages.Offset(input.Page),
	)

	return ListEnvironmentChecksOutput{
		Status:  EnvironmentChecksListed,
		Header:  header,
		Blocked: blocked(this.versionStateRepository.ListNewestVersionStatesIn(ctx, header.Environment.ID)),
		Checks:  this.toListedChecks(ctx, checks),
		Total:   total,
	}
}

func (this *ListEnvironmentChecksUseCase) toListedChecks(ctx context.Context, checks []model.CompatibilityCheck) []ListedCheck {
	var blockedIDs []int64
	for _, check := range checks {
		if !check.Deployable {
			blockedIDs = append(blockedIDs, check.ID)
		}
	}

	breaking := this.compatibilityRepository.ListBreakingCounterparts(ctx, blockedIDs)

	listed := make([]ListedCheck, 0, len(checks))
	for _, check := range checks {
		listed = append(listed, ListedCheck{Check: check, Breaking: breaking[check.ID]})
	}

	return listed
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
