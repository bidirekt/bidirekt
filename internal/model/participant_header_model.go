package model

import "github.com/guregu/null"

type ParticipantHeader struct {
	Participant   Participant
	LatestVersion null.String
	PublishedAt   null.Time
	Calls         int
	CalledBy      int
	Environments  int
	Versions      int
	Deployments   int
	Checks        int
}
