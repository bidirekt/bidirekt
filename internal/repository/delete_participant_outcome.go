package repository

type DeleteParticipantOutcome int

const (
	ParticipantDeleted DeleteParticipantOutcome = iota
	DeleteParticipantNotFound
	DeleteParticipantRuns
)
