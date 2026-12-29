package graphql

// GraphContract is a participant's contract version that is in a graph or consumes it.
type GraphContract struct {
	ParticipantID int64
	ContractID    int64
	Version       string
}
