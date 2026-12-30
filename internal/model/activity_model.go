package model

import "time"

type ActivityKind string

const (
	ActivityDeployment ActivityKind = "deployment"
	ActivityCheck      ActivityKind = "check"
)

type ActivityEvent struct {
	Kind        ActivityKind
	ID          int64
	At          time.Time
	Participant HistoryParticipant
	Version     string
	Environment HistoryEnvironment
	Deployable  bool
	RolledBack  bool
}
