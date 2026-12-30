package repository

type ReactivationOutcome int

const (
	ParticipantReactivated ReactivationOutcome = iota
	ReactivationParticipantNotFound
	ReactivationDecommissionNotFound
)
