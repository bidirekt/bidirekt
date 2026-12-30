package repository

type RenameParticipantOutcome int

const (
	ParticipantRenamed RenameParticipantOutcome = iota
	RenameParticipantNotFound
	RenameParticipantPublished
	RenameParticipantNameReserved
	RenameParticipantNameTaken
)

// RenameParticipantResult carries the reserving protocol's Message when the Outcome is RenameParticipantNameReserved.
type RenameParticipantResult struct {
	Outcome RenameParticipantOutcome
	Message string
}
