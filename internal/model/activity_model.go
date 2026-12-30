package model

import (
	"time"

	"github.com/guregu/null"
)

type ActivityKind string

const (
	ActivityPublication               ActivityKind = "publication"
	ActivityDeployment                ActivityKind = "deployment"
	ActivityCheck                     ActivityKind = "check"
	ActivityParticipantDecommissioned ActivityKind = "participant_decommissioned"
	ActivityParticipantReactivated    ActivityKind = "participant_reactivated"
	ActivityParticipantRenamed        ActivityKind = "participant_renamed"
	ActivityParticipantDeleted        ActivityKind = "participant_deleted"
	ActivityEnvironmentRenamed        ActivityKind = "environment_renamed"
	ActivityEnvironmentDeleted        ActivityKind = "environment_deleted"
)

// ActivityEvent is one row of the history. ID is unique only among the events of its table, never across kinds.
type ActivityEvent struct {
	Kind ActivityKind
	ID   int64
	At   time.Time
	// Participant is empty for a change to an environment.
	Participant   HistoryParticipant
	Version       string
	PublicationID null.Int
	// Environment is nil for what happens in no environment.
	Environment *HistoryEnvironment
	// NewName is set for a rename only.
	NewName    null.String
	Deployable bool
	RolledBack bool
}
