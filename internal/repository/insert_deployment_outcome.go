package repository

type InsertDeploymentOutcome int

const (
	DeploymentInserted InsertDeploymentOutcome = iota
	DeploymentAlreadyCurrent
	DeploymentDecommissioned
	DeploymentEnvironmentNotFound
	DeploymentDecommissionedInEnvironment
)
