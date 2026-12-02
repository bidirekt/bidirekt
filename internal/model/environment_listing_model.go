package model

type EnvironmentListing struct {
	ID             int64
	Name           string
	Running        int
	LastDeployment *Deployment
}
