package model

import "github.com/guregu/null"

type ParticipantHeader struct {
	Participant   Participant
	LatestVersion null.String
	Deployed      []Deployment
	Versions      int
	Deployments   int
	Checks        int
	Relations     int
}
