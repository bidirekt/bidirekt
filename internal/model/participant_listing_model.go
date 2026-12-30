package model

import "github.com/guregu/null"

type ParticipantListing struct {
	ID             int64
	Name           string
	Decommissioned bool
	LatestVersion  null.String
	PublishedAt    null.Time
	Calls          int
	CalledBy       int
}
