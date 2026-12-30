package compatibility_checker_test

import (
	"context"
	"testing"

	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

type removalWithoutVerdict struct{}

func (this removalWithoutVerdict) GetVerdict(context.Context, int64, int64) (*model.CompatibilityVerdict, bool) {
	return nil, false
}

type removalHooks struct {
	restcontracts.Plugin
	pairs            compatibility_checker.RemovalPairs
	environmentPairs compatibility_checker.RemovalPairs
}

func (this removalHooks) RemovalCounterparts(context.Context, *model.Participant, []model.Environment) compatibility_checker.RemovalPairs {
	return this.pairs
}

func (this removalHooks) RemovalCounterpartsFromEnvironment(context.Context, *model.Participant, model.Environment) compatibility_checker.RemovalPairs {
	return this.environmentPairs
}

func checkRemoval(hooks compatibility_checker.ProtocolHooks) compatibility_checker.RemovalReport {
	return compatibility_checker.NewCompatibilityChecker(removalWithoutVerdict{}, []compatibility_checker.ProtocolHooks{hooks}).
		CheckRemoval(context.Background(), &model.Participant{ID: 1, Name: "petstore_api"}, nil)
}

func removalPair(consumer string, provider, base *model.PersistedContract) compatibility_checker.ExtraPair {
	return compatibility_checker.ExtraPair{
		Resources: []model.PersistedResource{{
			Resource: model.Resource{
				ParticipantName:  consumer,
				Direction:        model.Consumes,
				Protocol:         restmodel.Protocol,
				Body:             model.Output,
				Identity:         restmodel.Identity{Endpoint: "/pets", Method: "get", Status: "200"},
				ConsumedProvider: null.StringFrom("pets_composed"),
			},
			ProviderHash: "get-pets",
		}},
		Contract:    provider,
		Base:        base,
		Counterpart: compatibility_checker.Counterpart{ParticipantName: consumer, Role: model.CounterpartConsumer},
	}
}

func removalProviderWithPets() *model.PersistedContract {
	return &model.PersistedContract{Resources: map[string]model.PersistedResource{"get-pets": {
		Resource: model.Resource{
			ParticipantName: "pets_composed",
			Direction:       model.Provides,
			Protocol:        restmodel.Protocol,
			Body:            model.Output,
			Identity:        restmodel.Identity{Endpoint: "/pets", Method: "get", Status: "200"},
		},
		ProviderHash: "get-pets",
	}}}
}

func TestCheckRemoval_AProtocolWithoutThePort_AnswersNobody(t *testing.T) {
	assert.Equal(t, compatibility_checker.RemovalReport{}, checkRemoval(restcontracts.New()))
}

func TestCheckRemoval_OnlyThePairsWithABreakMakeADependent(t *testing.T) {
	production := model.Environment{ID: 7, Name: "production"}
	empty := &model.PersistedContract{Resources: map[string]model.PersistedResource{}}

	report := checkRemoval(removalHooks{pairs: compatibility_checker.RemovalPairs{Pairs: []compatibility_checker.RemovalPair{
		{ExtraPair: removalPair("loses_it", empty, removalProviderWithPets()), Environment: production, Running: true},
		{ExtraPair: removalPair("keeps_it", removalProviderWithPets(), removalProviderWithPets()), Environment: production, Running: true},
		{ExtraPair: removalPair("never_had_it", empty, empty), Environment: production, Running: true},
	}}})

	assert.Equal(t, []model.ParticipantDependent{{Name: "loses_it", Environments: []string{"production"}}}, report.Dependents)
}

func TestCheckRemoval_ANewestVersionThatDoesNotRunInTheEnvironment_IsNotReportedAsRunningThere(t *testing.T) {
	report := checkRemoval(removalHooks{pairs: compatibility_checker.RemovalPairs{Pairs: []compatibility_checker.RemovalPair{
		{ExtraPair: removalPair("petstore_web", nil, nil), Environment: model.Environment{ID: 7, Name: "production"}, NewestPublished: true},
	}}})

	assert.Equal(t, []model.ParticipantDependent{{Name: "petstore_web", NewestPublished: true}}, report.Dependents)
}

func TestCheckRemoval_HandsBackTheCompositionsThatWouldBreak(t *testing.T) {
	broken := []compatibility_checker.BrokenComposition{{Name: "store", Environment: model.Environment{ID: 7, Name: "production"}, Errors: []string{"cause"}}}

	report := checkRemoval(removalHooks{pairs: compatibility_checker.RemovalPairs{BrokenCompositions: broken}})

	assert.Equal(t, broken, report.BrokenCompositions)
	assert.Empty(t, report.Dependents)
}

func TestCheckRemoval_HandsBackTheCompositionsThatServeNobodyWithoutTheParticipant(t *testing.T) {
	lost := []compatibility_checker.LostComposition{{Name: "store", Errors: []string{"cause"}}}

	report := checkRemoval(removalHooks{pairs: compatibility_checker.RemovalPairs{LostCompositions: lost}})

	assert.Equal(t, compatibility_checker.RemovalReport{LostCompositions: lost}, report)
}

func TestCheckRemovalFromEnvironment_AsksOnlyForTheEnvironmentAndKeepsThePairsWithABreak(t *testing.T) {
	production := model.Environment{ID: 7, Name: "production"}
	empty := &model.PersistedContract{Resources: map[string]model.PersistedResource{}}
	broken := []compatibility_checker.BrokenComposition{{Name: "store", Environment: production, Errors: []string{"cause"}}}
	hooks := removalHooks{
		pairs: compatibility_checker.RemovalPairs{Pairs: []compatibility_checker.RemovalPair{
			{ExtraPair: removalPair("elsewhere", empty, removalProviderWithPets()), Environment: model.Environment{ID: 8, Name: "staging"}, Running: true},
		}},
		environmentPairs: compatibility_checker.RemovalPairs{
			Pairs: []compatibility_checker.RemovalPair{
				{ExtraPair: removalPair("loses_it", empty, removalProviderWithPets()), Environment: production, Running: true},
				{ExtraPair: removalPair("keeps_it", removalProviderWithPets(), removalProviderWithPets()), Environment: production, Running: true},
			},
			BrokenCompositions: broken,
		},
	}

	report := compatibility_checker.NewCompatibilityChecker(removalWithoutVerdict{}, []compatibility_checker.ProtocolHooks{hooks}).
		CheckRemovalFromEnvironment(context.Background(), &model.Participant{ID: 1, Name: "petstore_api"}, production)

	assert.Equal(t, compatibility_checker.RemovalReport{
		Dependents:         []model.ParticipantDependent{{Name: "loses_it", Environments: []string{"production"}}},
		BrokenCompositions: broken,
	}, report)
}
