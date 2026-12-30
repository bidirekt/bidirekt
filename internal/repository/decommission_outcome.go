package repository

type DecommissionOutcome int

const (
	ParticipantDecommissioned DecommissionOutcome = iota
	DecommissionParticipantNotFound
	DecommissionEnvironmentNotFound
	DecommissionNeverRan
	DecommissionAlreadyExists
)
