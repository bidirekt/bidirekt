package model

import "time"

type Deployment struct {
	ID          int64
	Participant HistoryParticipant
	Version     string
	Environment HistoryEnvironment
	Rollback    bool
	DeployedAt  time.Time
}

func NewDeployment(participant *Participant, version string, environment *Environment) *Deployment {
	return &Deployment{
		Participant: NewHistoryParticipant(participant.ID, participant.Name),
		Version:     version,
		Environment: NewHistoryEnvironment(environment.ID, environment.Name),
	}
}
