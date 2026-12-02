package model

import "time"

type PublishedVersion struct {
	Version     string
	PublishedAt time.Time
	DeployedIn  []Environment
}
