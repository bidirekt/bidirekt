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
	Participant Participant
	Version     string
	Environment Environment
	Deployable  bool
	RolledBack  bool
}
