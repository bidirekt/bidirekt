package repository

import "context"

// Link is a protocol's link to one of its own pages, drawn by the core's pages as it comes.
type Link struct {
	EnvironmentID int64
	Label         string
	URL           string
}

// EnvironmentName is a name valid in one environment only.
type EnvironmentName struct {
	EnvironmentID int64
	Name          string
}

// Links are what a protocol links from the core's pages; it panics on a database error.
type Links interface {
	ParticipantLinks(ctx context.Context, q Querier, participantID int64) []Link
	// CounterpartURL is the page of a counterpart that is not a participant.
	CounterpartURL(ctx context.Context, q Querier, name string) (url string, found bool)
	// CounterpartURLs are, by name, the pages of the names that are counterparts and not participants.
	CounterpartURLs(ctx context.Context, q Querier, names []string) map[string]string
	// ProviderAliases are, by participant, the other names a consumer calls each participant by, each in the environment where its running version answers to it.
	ProviderAliases(ctx context.Context, q Querier, participantIDs []int64) map[int64][]EnvironmentName
}
