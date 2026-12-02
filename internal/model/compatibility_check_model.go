package model

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/guregu/null"
)

type CompatibilityCheck struct {
	ID              int64
	ParticipantID   int64
	ParticipantName string
	ContractID      int64
	Version         string
	EnvironmentID   int64
	EnvironmentName string
	Deployable      bool
	Report          json.RawMessage
	CreatedAt       time.Time
}

type CompatibilityCheckResult struct {
	ID                       int64
	CheckID                  int64
	CounterpartName          string
	CounterpartParticipantID null.Int
	CounterpartVersion       null.String
	VerdictContractIDOne     null.Int
	VerdictContractIDTwo     null.Int
	Deployable               bool
	Role                     CounterpartRole
}

func BreakingCounterparts(results []CompatibilityCheckResult) []string {
	var names []string
	for _, result := range results {
		if !result.Deployable {
			names = append(names, result.CounterpartName)
		}
	}
	slices.Sort(names)

	return names
}
