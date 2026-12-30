package model

import (
	"time"

	"github.com/guregu/null"
)

type ActivityKind string

const (
	ActivityDeployment ActivityKind = "deployment"
	ActivityCheck      ActivityKind = "check"
)

type ActivityEvent struct {
	Kind          ActivityKind
	ID            int64
	At            time.Time
	Participant   HistoryParticipant
	Version       string
	PublicationID null.Int
	Environment   HistoryEnvironment
	Deployable    bool
	RolledBack    bool
}
