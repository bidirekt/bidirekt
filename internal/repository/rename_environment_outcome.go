package repository

type RenameEnvironmentOutcome int

const (
	EnvironmentRenamed RenameEnvironmentOutcome = iota
	RenameEnvironmentNotFound
	RenameEnvironmentInUse
	RenameEnvironmentNameTaken
)
