package model

import "time"

type VersionState struct {
	Participant    Participant
	Version        string
	Environment    Environment
	Running        bool
	RunningVersion string
	DeployedAt     time.Time
	LatestCheck    *StateCheck
	RanBefore      bool
	// Decommissioned is whether the participant is decommissioned in the environment, or everywhere.
	Decommissioned bool
	// CanDecommission is whether any version of the participant ran there and no decommission says it was turned off.
	CanDecommission bool
}

type StateCheck struct {
	ID         int64
	Deployable bool
	CreatedAt  time.Time
}

type CellState int

const (
	CellNotAsked CellState = iota
	CellUpToDate
	CellBlocked
	CellReady
	CellDecommissioned
)

type VersionPageState int

const (
	VersionNotAsked VersionPageState = iota
	VersionDeployedNow
	VersionBlocked
	VersionReady
	VersionNotDeployed
	VersionDecommissioned
)

func (this VersionState) ToCellState() CellState {
	switch {
	case this.Decommissioned:
		return CellDecommissioned
	case this.Running:
		return CellUpToDate
	case this.LatestCheck == nil:
		return CellNotAsked
	case this.LatestCheck.Deployable:
		return CellReady
	}

	return CellBlocked
}

func (this VersionState) ToVersionPageState() VersionPageState {
	switch {
	case this.Decommissioned:
		return VersionDecommissioned
	case this.Running:
		return VersionDeployedNow
	case this.LatestCheck != nil && this.LatestCheck.Deployable:
		return VersionReady
	case this.LatestCheck != nil:
		return VersionBlocked
	case this.RanBefore:
		return VersionNotDeployed
	}

	return VersionNotAsked
}
