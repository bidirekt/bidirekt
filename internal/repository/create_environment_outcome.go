package repository

type CreateEnvironmentOutcome int

const (
	EnvironmentCreated CreateEnvironmentOutcome = iota
	EnvironmentExists
	EnvironmentAfterNotFound
)
