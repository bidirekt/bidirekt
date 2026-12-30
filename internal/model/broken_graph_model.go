package model

// BrokenGraph composes today in the environment and would not without a participant.
type BrokenGraph struct {
	Name        string
	Environment Environment
	Errors      []string
}
