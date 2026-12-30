package model

// LostGraph serves nobody without a participant.
type LostGraph struct {
	Name string
	// Errors say why the other subgraphs do not compose, and are empty when there is no other subgraph.
	Errors []string
}
