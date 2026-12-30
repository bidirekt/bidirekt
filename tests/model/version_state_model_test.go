package model_test

import (
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/stretchr/testify/assert"
)

var (
	versionStateCheckedAt = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	versionStateSaidYes   = &model.StateCheck{ID: 7, Deployable: true, CreatedAt: versionStateCheckedAt}
	versionStateSaidNo    = &model.StateCheck{ID: 8, Deployable: false, CreatedAt: versionStateCheckedAt}
)

func TestToCellState_RunningIsUpToDateWhateverTheLatestCheckSaid(t *testing.T) {
	assert.Equal(t, model.CellUpToDate, model.VersionState{Running: true}.ToCellState())
	assert.Equal(t, model.CellUpToDate, model.VersionState{Running: true, LatestCheck: versionStateSaidNo}.ToCellState())
	assert.Equal(t, model.CellUpToDate, model.VersionState{Running: true, LatestCheck: versionStateSaidYes, RanBefore: true}.ToCellState())
}

func TestToCellState_NotRunningAndLatestCheckSaidNoIsBlocked(t *testing.T) {
	assert.Equal(t, model.CellBlocked, model.VersionState{LatestCheck: versionStateSaidNo}.ToCellState())
	assert.Equal(t, model.CellBlocked, model.VersionState{LatestCheck: versionStateSaidNo, RanBefore: true}.ToCellState())
}

func TestToCellState_NotRunningAndLatestCheckSaidYesIsReady(t *testing.T) {
	assert.Equal(t, model.CellReady, model.VersionState{LatestCheck: versionStateSaidYes}.ToCellState())
	assert.Equal(t, model.CellReady, model.VersionState{LatestCheck: versionStateSaidYes, RanBefore: true}.ToCellState())
}

func TestToCellState_NotRunningAndNeverCheckedIsNotAsked(t *testing.T) {
	assert.Equal(t, model.CellNotAsked, model.VersionState{}.ToCellState())
	assert.Equal(t, model.CellNotAsked, model.VersionState{RanBefore: true}.ToCellState())
}

func TestToVersionPageState_RunningIsDeployedNowWhateverElseHolds(t *testing.T) {
	assert.Equal(t, model.VersionDeployedNow, model.VersionState{Running: true}.ToVersionPageState())
	assert.Equal(t, model.VersionDeployedNow, model.VersionState{Running: true, LatestCheck: versionStateSaidNo, RanBefore: true}.ToVersionPageState())
}

func TestToVersionPageState_ACheckComesBeforeHavingRunThere(t *testing.T) {
	assert.Equal(t, model.VersionBlocked, model.VersionState{LatestCheck: versionStateSaidNo}.ToVersionPageState())
	assert.Equal(t, model.VersionBlocked, model.VersionState{LatestCheck: versionStateSaidNo, RanBefore: true}.ToVersionPageState())
	assert.Equal(t, model.VersionReady, model.VersionState{LatestCheck: versionStateSaidYes}.ToVersionPageState())
	assert.Equal(t, model.VersionReady, model.VersionState{LatestCheck: versionStateSaidYes, RanBefore: true}.ToVersionPageState())
}

func TestToVersionPageState_RanBeforeWithoutACheckIsNotDeployed(t *testing.T) {
	assert.Equal(t, model.VersionNotDeployed, model.VersionState{RanBefore: true}.ToVersionPageState())
}

func TestToVersionPageState_NothingHeldIsNotAsked(t *testing.T) {
	assert.Equal(t, model.VersionNotAsked, model.VersionState{}.ToVersionPageState())
}

func TestDecommissioned_WinsOverTheLatestCheckAndOverHavingRunThere(t *testing.T) {
	for _, state := range []model.VersionState{
		{Decommissioned: true},
		{Decommissioned: true, RanBefore: true},
		{Decommissioned: true, LatestCheck: versionStateSaidNo},
		{Decommissioned: true, LatestCheck: versionStateSaidYes},
	} {
		assert.Equal(t, model.CellDecommissioned, state.ToCellState())
		assert.Equal(t, model.VersionDecommissioned, state.ToVersionPageState())
	}
}
