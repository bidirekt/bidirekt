package model

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/guregu/null"
)

type CompatibilityCheck struct {
	ID            int64
	Participant   HistoryParticipant
	ContractID    null.Int
	Version       string
	PublicationID null.Int
	Environment   HistoryEnvironment
	Deployable    bool
	Report        json.RawMessage
	CreatedAt     time.Time
}

type CompatibilityCheckResult struct {
	ID                       int64
	CheckID                  int64
	CounterpartName          string
	CounterpartParticipantID null.Int
	// CounterpartCurrentName is null when the counterpart is not registered, or was deleted since.
	CounterpartCurrentName null.String
	CounterpartVersion     null.String
	VerdictContractIDOne   null.Int
	VerdictContractIDTwo   null.Int
	Deployable             bool
	Role                   CounterpartRole
}

type BlockingCounterparts struct {
	Breaks        []string
	NeedsDeployed []string
}

func ToBlockingCounterparts(results []CompatibilityCheckResult) BlockingCounterparts {
	var blocking BlockingCounterparts
	for _, result := range results {
		switch {
		case result.Deployable:
		case result.CounterpartVersion.Valid:
			blocking.Breaks = append(blocking.Breaks, result.CounterpartName)
		default:
			blocking.NeedsDeployed = append(blocking.NeedsDeployed, result.CounterpartName)
		}
	}
	slices.Sort(blocking.Breaks)
	slices.Sort(blocking.NeedsDeployed)

	return blocking
}

func (this BlockingCounterparts) Any() bool {
	return len(this.Breaks) > 0 || len(this.NeedsDeployed) > 0
}
