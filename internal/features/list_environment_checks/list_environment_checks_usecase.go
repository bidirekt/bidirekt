package list_environment_checks

import (
	"context"
	"slices"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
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
	Breaking []string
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
		ctx, header.Environment.ID, input.Tab == TabBlocked, input.Name, pages.PageSize, pages.Offset(input.Page),
	)

	return ListEnvironmentChecksOutput{
		Status:  EnvironmentChecksListed,
		Header:  header,
		Blocked: blockedIn(this.versionStateRepository.ListNewestVersionStates(ctx), header.Environment.ID),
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

	var resultsByCheck map[int64][]model.CompatibilityCheckResult
	if len(blockedIDs) > 0 {
		resultsByCheck = this.compatibilityRepository.ListResultsOfChecks(ctx, blockedIDs)
	}

	listed := make([]ListedCheck, 0, len(checks))
	for _, check := range checks {
		var breaking []string
		for _, result := range resultsByCheck[check.ID] {
			if !result.Deployable {
				breaking = append(breaking, result.CounterpartName)
			}
		}
		slices.Sort(breaking)
		listed = append(listed, ListedCheck{Check: check, Breaking: breaking})
	}

	return listed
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
