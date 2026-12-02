package model

import "github.com/guregu/null"

type EnvironmentHeader struct {
	Environment    Environment
	Running        int
	LastDeployedAt null.Time
	Deployments    int
	Checks         int
}
