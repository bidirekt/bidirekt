package model

import "time"

type ContractVersion struct {
	ID              int64
	ParticipantID   int64
	ParticipantName string
	// Decommissioned is whether the participant was decommissioned in every environment where it ran.
	Decommissioned bool
	Version        string
	Files          []ContractFile
	CreatedAt      time.Time
	Newest         bool
}
