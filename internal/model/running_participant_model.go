package model

import "time"

type RunningParticipant struct {
	Participant Participant
	Version     string
	DeployedAt  time.Time
}
