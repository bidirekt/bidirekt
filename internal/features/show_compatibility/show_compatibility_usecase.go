package show_compatibility

import (
	"context"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/guregu/null"
)

type ShowCompatibilityStatus int

const (
	CompatibilityShown ShowCompatibilityStatus = iota
	EnvironmentNotFound
)

type Tab string

const (
	TabAttention Tab = "attention"
	TabBlocked   Tab = "blocked"
	TabReady     Tab = "ready"
	TabAll       Tab = "all"
)

var tabs = []Tab{TabAttention, TabBlocked, TabReady, TabAll}

type ShowCompatibilityInput struct {
	Tab           Tab
	EnvironmentID null.Int
	Name          string
	Open          string
	Page          int64
}

type MatrixRow struct {
	Participant model.Participant
	Version     string
	Cells       []model.VersionState
}

type ShowCompatibilityOutput struct {
	Status       ShowCompatibilityStatus
	Environments []model.Environment
	Environment  *model.Environment
	Columns      []model.Environment
	Counts       map[Tab]int
	Rows         []MatrixRow
	Total        int
	Breaking     map[int64]model.BlockingCounterparts
	Reports      map[int64]breakreport.StoredReport
}

type ShowCompatibilityUseCase struct {
	versionStateRepository  *repository.VersionStateRepository
	environmentRepository   *repository.EnvironmentRepository
	compatibilityRepository *repository.CompatibilityRepository
	reportReader            *breakreport.Reader
}

func NewShowCompatibilityUseCase(
	versionStateRepository *repository.VersionStateRepository,
	environmentRepository *repository.EnvironmentRepository,
	compatibilityRepository *repository.CompatibilityRepository,
	reportReader *breakreport.Reader,
) *ShowCompatibilityUseCase {
	return &ShowCompatibilityUseCase{
		versionStateRepository:  versionStateRepository,
		environmentRepository:   environmentRepository,
		compatibilityRepository: compatibilityRepository,
		reportReader:            reportReader,
	}
}

func (this *ShowCompatibilityUseCase) Execute(ctx context.Context, input ShowCompatibilityInput) ShowCompatibilityOutput {
	environments := this.environmentRepository.List(ctx)

	var environment *model.Environment
	columns := environments
	if input.EnvironmentID.Valid {
		index := slices.IndexFunc(environments, func(environment model.Environment) bool {
			return environment.ID == input.EnvironmentID.Int64
		})
		if index < 0 {
			return ShowCompatibilityOutput{Status: EnvironmentNotFound}
		}
		environment = &environments[index]
		columns = []model.Environment{*environment}
	}

	counts := make(map[Tab]int, len(tabs))
	var listed []MatrixRow
	for _, row := range toMatrixRows(columns, this.versionStateRepository.ListNewestVersionStates(ctx)) {
		if !strings.Contains(row.Participant.Name, strings.ToLower(input.Name)) {
			continue
		}
		for _, tab := range tabs {
			if row.isIn(tab) {
				counts[tab]++
			}
		}
		if row.isIn(input.Tab) {
			listed = append(listed, row)
		}
	}

	shown := listed[min(pages.Offset(input.Page), len(listed)):min(pages.Offset(input.Page)+pages.PageSize, len(listed))]

	return ShowCompatibilityOutput{
		Status:       CompatibilityShown,
		Environments: environments,
		Environment:  environment,
		Columns:      columns,
		Counts:       counts,
		Rows:         shown,
		Total:        len(listed),
		Breaking:     this.compatibilityRepository.ListBreakingCounterparts(ctx, failedCheckIDs(shown)),
		Reports:      this.reportsOf(ctx, openedCheckIDs(shown, input.Open)),
	}
}

func toMatrixRows(environments []model.Environment, states []model.VersionState) []MatrixRow {
	statesByParticipant := make(map[int64]map[int64]model.VersionState)
	var rows []MatrixRow
	for _, state := range states {
		if _, seen := statesByParticipant[state.Participant.ID]; !seen {
			statesByParticipant[state.Participant.ID] = map[int64]model.VersionState{}
			rows = append(rows, MatrixRow{Participant: state.Participant, Version: state.Version})
		}
		statesByParticipant[state.Participant.ID][state.Environment.ID] = state
	}

	for i, row := range rows {
		for _, environment := range environments {
			state, found := statesByParticipant[row.Participant.ID][environment.ID]
			if !found {
				state = model.VersionState{Participant: row.Participant, Version: row.Version, Environment: environment}
			}
			rows[i].Cells = append(rows[i].Cells, state)
		}
	}

	return rows
}

func (this MatrixRow) isIn(tab Tab) bool {
	if tab == TabAll {
		return true
	}

	for _, cell := range this.Cells {
		switch cell.ToCellState() {
		case model.CellBlocked:
			if tab != TabReady {
				return true
			}
		case model.CellReady:
			if tab != TabBlocked {
				return true
			}
		}
	}

	return false
}

// failedCheckIDs include those of deployed versions: one runs on, whatever its latest check found.
func failedCheckIDs(rows []MatrixRow) []int64 {
	var ids []int64
	for _, row := range rows {
		for _, cell := range row.Cells {
			if !cell.Decommissioned && cell.LatestCheck != nil && !cell.LatestCheck.Deployable {
				ids = append(ids, cell.LatestCheck.ID)
			}
		}
	}

	return ids
}

func openedCheckIDs(rows []MatrixRow, open string) []int64 {
	var ids []int64
	for _, row := range rows {
		if row.Participant.Name != open {
			continue
		}
		for _, cell := range row.Cells {
			if cell.LatestCheck != nil {
				ids = append(ids, cell.LatestCheck.ID)
			}
		}
	}

	return ids
}

func (this *ShowCompatibilityUseCase) reportsOf(ctx context.Context, checkIDs []int64) map[int64]breakreport.StoredReport {
	reports := make(map[int64]breakreport.StoredReport, len(checkIDs))
	if len(checkIDs) == 0 {
		return reports
	}

	results := this.compatibilityRepository.ListResultsOfChecks(ctx, checkIDs)
	for _, check := range this.compatibilityRepository.ListChecks(ctx, checkIDs) {
		reports[check.ID] = this.reportReader.FromStoredCheck(check, results[check.ID])
	}

	return reports
}
