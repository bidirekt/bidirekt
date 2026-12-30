package repository

type DeleteEnvironmentOutcome int

const (
	EnvironmentDeleted DeleteEnvironmentOutcome = iota
	DeleteEnvironmentNotFound
	DeleteEnvironmentInUse
)
