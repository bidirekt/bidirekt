package model

import (
	"time"

	"github.com/guregu/null"
)

type Deployment struct {
	ID          int64
	Participant HistoryParticipant
	Version     string
	// PublicationID is null when no publication matches the version.
	PublicationID null.Int
	Environment   HistoryEnvironment
	Rollback      bool
	DeployedAt    time.Time
}

func NewDeployment(participant *Participant, version string, environment *Environment) *Deployment {
	return &Deployment{
		Participant: NewHistoryParticipant(participant.ID, participant.Name),
		Version:     version,
		Environment: NewHistoryEnvironment(environment.ID, environment.Name),
	}
}
