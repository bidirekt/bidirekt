package compatibility_checker

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/contracts/schemagraph"
	"github.com/bidirekt/bidirekt/internal/model"
)

type ProtocolHooks interface {
	Protocol() model.Protocol
	NewReportTree() ReportTree
	BodyReading(body model.BodyRole) BodyReading
}

type NotFoundRefiner interface {
	// Called only when the counterparts hold a provider hint for the consumer's provider hash.
	RefineNotFound(hint any) (reason model.BreakingReason, details map[string]string, refined bool)
}

type RemovedRefiner interface {
	// Called once per removed provider resource, before its consumers are walked.
	RefineRemoved(removed *model.PersistedResource, checkedResources map[string]model.PersistedResource) (reason model.BreakingReason, details map[string]string, refined bool)
}

type FieldNamer interface {
	// Names a field of the resource whose schema name means less to a reader than the resource itself.
	FieldName(resource *model.PersistedResource, site schemagraph.Site) (name string, named bool)
}

type TypeNamer interface {
	// Names the type of a node as the protocol writes it.
	TypeName(node schemagraph.Node) (name string, named bool)
}

type ReportTree interface {
	ReportKey() string
	Append(location map[string]string, reportBreak model.ReportBreak)
	IsEmpty() bool
}

// ExtraCounterparts is the port of a protocol whose counterparts do not come from the deployments directly, or
// whose breaks a comparison with one contract doesn't find. The checker leaves the providers it takes over, for
// the resources of its protocol, to the pairs it hands back.
type ExtraCounterparts interface {
	ExtraCounterparts(ctx context.Context, contract *model.PersistedContract, environment *model.Environment) ExtraPairs
}

type ExtraPairs struct {
	Providers map[string]bool
	Pairs     []ExtraPair
}

// ExtraPair compares the resources a consumer reads with a provider held in memory; when the provider has no
// contract, its ready break applies to each of them instead. When the provider is the side under check, Base is
// the provider before the change: a break it also has at the same path is not the change's.
type ExtraPair struct {
	Resources   []model.PersistedResource
	Contract    *model.PersistedContract
	Counterpart Counterpart
	ReadyBreak  ReadyBreak
	Base        *model.PersistedContract
	// Details are added to the details of every break the pair finds.
	Details map[string]string
}

type ReadyBreak struct {
	Reason  model.BreakingReason
	Details map[string]string
}

// RemovalCounterparts is the port of a protocol where a participant can be used under a name other than its own.
type RemovalCounterparts interface {
	// RemovalCounterparts is for a participant that leaves the broker.
	RemovalCounterparts(ctx context.Context, participant *model.Participant, environments []model.Environment) RemovalPairs
	// RemovalCounterpartsFromEnvironment is for a participant that leaves one environment and stays in the others.
	RemovalCounterpartsFromEnvironment(ctx context.Context, participant *model.Participant, environment model.Environment) RemovalPairs
}

type RemovalPairs struct {
	Pairs []RemovalPair
	// BrokenCompositions compose today in an environment and would not without the participant.
	BrokenCompositions []BrokenComposition
	// LostCompositions serve nobody without the participant, so every consumer of theirs depends on it.
	LostCompositions []LostComposition
}

// RemovalPair is one version of a consumer, compared in one environment.
type RemovalPair struct {
	ExtraPair
	Environment model.Environment
	// Running is whether the version runs in Environment.
	Running         bool
	NewestPublished bool
}

type BrokenComposition struct {
	Name        string
	Environment model.Environment
	Errors      []string
}

type LostComposition struct {
	Name string
	// Errors say why the other members do not compose, and are empty when there is no other member.
	Errors []string
}
