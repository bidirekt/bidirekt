package repository

import "github.com/bidirekt/bidirekt/internal/model"

type PublishOutcome int

const (
	Published PublishOutcome = iota
	PublishConflicted
	PublishRefused
	PublishDecommissioned
)

// PublishResult carries the Refusal when the Outcome is PublishRefused.
type PublishResult struct {
	Outcome PublishOutcome
	Refusal model.Refusal
}
