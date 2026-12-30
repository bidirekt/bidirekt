package participant_usage_test

import (
	"context"
	"testing"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/contracts/participant_usage"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
)

var (
	staging    = model.Environment{ID: 1, Name: "staging"}
	production = model.Environment{ID: 2, Name: "production"}
)

type dependentsByName []model.ParticipantDependent

func (this dependentsByName) ListDependents(context.Context, *model.Participant) []model.ParticipantDependent {
	return this
}

type noVerdict struct{}

func (this noVerdict) GetVerdict(context.Context, int64, int64) (*model.CompatibilityVerdict, bool) {
	return nil, false
}

type graphHooks struct {
	restcontracts.Plugin
	pairs compatibility_checker.RemovalPairs
}

func (this graphHooks) RemovalCounterparts(context.Context, *model.Participant, []model.Environment) compatibility_checker.RemovalPairs {
	return this.pairs
}

func (this graphHooks) RemovalCounterpartsFromEnvironment(context.Context, *model.Participant, model.Environment) compatibility_checker.RemovalPairs {
	return this.pairs
}

func findUsage(byName dependentsByName, byGraph compatibility_checker.RemovalPairs) participant_usage.Usage {
	checker := compatibility_checker.NewCompatibilityChecker(noVerdict{}, []compatibility_checker.ProtocolHooks{graphHooks{pairs: byGraph}})

	return participant_usage.NewParticipantUsage(byName, checker).
		Find(context.Background(), &model.Participant{ID: 1, Name: "petstore_api"}, []model.Environment{staging, production})
}

func brokenConsumer(consumer string, environment model.Environment) compatibility_checker.RemovalPair {
	return compatibility_checker.RemovalPair{
		ExtraPair: compatibility_checker.ExtraPair{
			Resources: []model.PersistedResource{{
				Resource: model.Resource{
					ParticipantName:  consumer,
					Direction:        model.Consumes,
					Protocol:         restmodel.Protocol,
					Body:             model.Output,
					Identity:         restmodel.Identity{Endpoint: "/pets", Method: "get", Status: "200"},
					ConsumedProvider: null.StringFrom("store"),
				},
				ProviderHash: "get-pets",
			}},
			Counterpart: compatibility_checker.Counterpart{ParticipantName: consumer, Role: model.CounterpartConsumer},
		},
		Environment: environment,
		Running:     true,
	}
}

func TestFind_NobodyConsumesIt_IsNotInUse(t *testing.T) {
	usage := findUsage(nil, compatibility_checker.RemovalPairs{})

	assert.False(t, usage.InUse())
	assert.Empty(t, usage.Dependents)
	assert.Empty(t, usage.BrokenGraphs)
}

func TestFind_JoinsWhoConsumesItByNameAndByGraph_OnceEachByNameWithTheEnvironmentsInOrder(t *testing.T) {
	usage := findUsage(
		dependentsByName{
			{Name: "petstore_web", Environments: []string{"production"}},
			{Name: "petstore_mobile", NewestPublished: true},
		},
		compatibility_checker.RemovalPairs{Pairs: []compatibility_checker.RemovalPair{
			brokenConsumer("petstore_web", staging),
			brokenConsumer("petstore_admin", production),
		}},
	)

	assert.True(t, usage.InUse())
	assert.Equal(t, []model.ParticipantDependent{
		{Name: "petstore_admin", Environments: []string{"production"}},
		{Name: "petstore_mobile", NewestPublished: true},
		{Name: "petstore_web", Environments: []string{"staging", "production"}},
	}, usage.Dependents)
}

func TestFind_AGraphThatWouldStopComposing_IsNotInUseWithoutAnyDependent(t *testing.T) {
	usage := findUsage(nil, compatibility_checker.RemovalPairs{
		BrokenCompositions: []compatibility_checker.BrokenComposition{{Name: "store", Environment: production, Errors: []string{"cause"}}},
	})

	assert.False(t, usage.InUse())
	assert.Empty(t, usage.Dependents)
	assert.Empty(t, usage.BrokenGraphs)
}

func TestFind_HandsBackTheGraphsThatServeNobodyWithoutIt(t *testing.T) {
	usage := findUsage(nil, compatibility_checker.RemovalPairs{
		Pairs:            []compatibility_checker.RemovalPair{brokenConsumer("petstore_web", production)},
		LostCompositions: []compatibility_checker.LostComposition{{Name: "pets"}, {Name: "store", Errors: []string{"cause"}}},
	})

	assert.Equal(t, []model.LostGraph{{Name: "pets"}, {Name: "store", Errors: []string{"cause"}}}, usage.LostGraphs)
}

func TestFindInEnvironment_KeepsOnlyWhoRunsThere(t *testing.T) {
	newestThatRunsNowhere := brokenConsumer("petstore_kiosk", production)
	newestThatRunsNowhere.Running, newestThatRunsNowhere.NewestPublished = false, true
	checker := compatibility_checker.NewCompatibilityChecker(noVerdict{}, []compatibility_checker.ProtocolHooks{graphHooks{pairs: compatibility_checker.RemovalPairs{
		Pairs:              []compatibility_checker.RemovalPair{brokenConsumer("petstore_admin", production), newestThatRunsNowhere},
		BrokenCompositions: []compatibility_checker.BrokenComposition{{Name: "store", Environment: production, Errors: []string{"cause"}}},
	}}})

	usage := participant_usage.NewParticipantUsage(dependentsByName{
		{Name: "petstore_mobile", NewestPublished: true},
		{Name: "petstore_site", Environments: []string{"staging"}},
		{Name: "petstore_web", Environments: []string{"staging", "production"}, NewestPublished: true},
	}, checker).FindInEnvironment(context.Background(), &model.Participant{ID: 1, Name: "petstore_api"}, production)

	assert.Equal(t, []model.ParticipantDependent{
		{Name: "petstore_admin", Environments: []string{"production"}},
		{Name: "petstore_web", Environments: []string{"production"}, NewestPublished: true},
	}, usage.Dependents)
	assert.Equal(t, []model.BrokenGraph{{Name: "store", Environment: production, Errors: []string{"cause"}}}, usage.BrokenGraphs)
}
