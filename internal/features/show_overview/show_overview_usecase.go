package show_overview

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const day = 24 * time.Hour

type ShowOverviewStatus int

const (
	BrokerFilled ShowOverviewStatus = iota
	BrokerEmpty
)

type ShowOverviewInput struct {
	Now  time.Time
	Days int
}

type FlowEnvironment struct {
	model.OverviewEnvironment
	Blocked int
	Ready   int
}

type BlockedVersion struct {
	Participant string
	Version     string
	Environment string
	CheckID     int64
	Breaking    model.BlockingCounterparts
}

type ShowOverviewOutput struct {
	Status        ShowOverviewStatus
	Numbers       model.OverviewNumbers
	HasHistory    bool
	Recorded      model.OverviewRecorded
	Published     bool
	Stuck         int
	Blocked       []BlockedVersion
	Flow          []FlowEnvironment
	Days          []model.OverviewDay
	WouldBeBroken int
}

type ShowOverviewUseCase struct {
	overviewRepository      *repository.OverviewRepository
	versionStateRepository  *repository.VersionStateRepository
	compatibilityRepository *repository.CompatibilityRepository
}

func NewShowOverviewUseCase(
	overviewRepository *repository.OverviewRepository,
	versionStateRepository *repository.VersionStateRepository,
	compatibilityRepository *repository.CompatibilityRepository,
) *ShowOverviewUseCase {
	return &ShowOverviewUseCase{
		overviewRepository:      overviewRepository,
		versionStateRepository:  versionStateRepository,
		compatibilityRepository: compatibilityRepository,
	}
}

func (this *ShowOverviewUseCase) Execute(ctx context.Context, input ShowOverviewInput) ShowOverviewOutput {
	firstDay := input.Now.UTC().Truncate(day).Add(-time.Duration(input.Days-1) * day)
	overview := this.overviewRepository.Read(ctx, firstDay)
	if overview.Numbers.Participants == 0 || overview.Numbers.Environments == 0 {
		return ShowOverviewOutput{Status: BrokerEmpty, Numbers: overview.Numbers, HasHistory: overview.HasHistory, Recorded: overview.Recorded}
	}

	states := this.versionStateRepository.ListNewestVersionStates(ctx)
	blockedIn := make(map[int64]int)
	readyIn := make(map[int64]int)
	stuck := make(map[int64]bool)
	var blocked []BlockedVersion
	var blockedCheckIDs []int64
	for _, state := range states {
		switch state.ToCellState() {
		case model.CellBlocked:
			blockedIn[state.Environment.ID]++
			stuck[state.Participant.ID] = true
			blocked = append(blocked, BlockedVersion{
				Participant: state.Participant.Name,
				Version:     state.Version,
				Environment: state.Environment.Name,
				CheckID:     state.LatestCheck.ID,
			})
			blockedCheckIDs = append(blockedCheckIDs, state.LatestCheck.ID)
		case model.CellReady:
			readyIn[state.Environment.ID]++
		}
	}

	flow := make([]FlowEnvironment, 0, len(overview.Environments))
	for _, environment := range overview.Environments {
		flow = append(flow, FlowEnvironment{
			OverviewEnvironment: environment,
			Blocked:             blockedIn[environment.Environment.ID],
			Ready:               readyIn[environment.Environment.ID],
		})
	}

	results := this.listResultsOfChecks(ctx, blockedCheckIDs)
	for index := range blocked {
		blocked[index].Breaking = model.ToBlockingCounterparts(results[blocked[index].CheckID])
	}

	return ShowOverviewOutput{
		Status:        BrokerFilled,
		Numbers:       overview.Numbers,
		HasHistory:    overview.HasHistory,
		Recorded:      overview.Recorded,
		Published:     len(states) > 0,
		Stuck:         len(stuck),
		Blocked:       blocked,
		Flow:          flow,
		Days:          toChartDays(overview.Days, firstDay, input.Days),
		WouldBeBroken: countWouldBeBroken(results),
	}
}

func (this *ShowOverviewUseCase) listResultsOfChecks(ctx context.Context, checkIDs []int64) map[int64][]model.CompatibilityCheckResult {
	if len(checkIDs) == 0 {
		return nil
	}

	return this.compatibilityRepository.ListResultsOfChecks(ctx, checkIDs)
}

func countWouldBeBroken(resultsOfChecks map[int64][]model.CompatibilityCheckResult) int {
	broken := make(map[int64]bool)
	for _, results := range resultsOfChecks {
		for _, result := range results {
			if !result.Deployable && result.CounterpartParticipantID.Valid && result.CounterpartVersion.Valid {
				broken[result.CounterpartParticipantID.Int64] = true
			}
		}
	}

	return len(broken)
}

func toChartDays(stored []model.OverviewDay, firstDay time.Time, count int) []model.OverviewDay {
	byDay := make(map[int64]model.OverviewDay, len(stored))
	for _, storedDay := range stored {
		byDay[storedDay.Day.Unix()] = storedDay
	}

	days := make([]model.OverviewDay, 0, count)
	for index := range count {
		at := firstDay.Add(time.Duration(index) * day)
		chartDay := byDay[at.Unix()]
		chartDay.Day = at
		days = append(days, chartDay)
	}

	return days
}
