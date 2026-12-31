package compatibility_checker_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/model"
)

type extraBaseHooks struct {
	graphqlcontracts.Plugin
	pair compatibility_checker.ExtraPair
}

func (this extraBaseHooks) ExtraCounterparts(context.Context, *model.PersistedContract, *model.Environment) compatibility_checker.ExtraPairs {
	return compatibility_checker.ExtraPairs{Pairs: []compatibility_checker.ExtraPair{this.pair}}
}

type extraBaseBreak struct {
	reason   model.BreakingReason
	property string
	argument string
}

func extraBaseContract(provider model.PersistedResource) *model.PersistedContract {
	return &model.PersistedContract{Resources: map[string]model.PersistedResource{provider.ProviderHash: provider}}
}

func extraBreaksOverBase(consumerSchemas, baseSchemas, candidateSchemas model.Schemas) []extraBaseBreak {
	consumer, base := reviewsResources(consumerSchemas, baseSchemas)
	_, candidate := reviewsResources(consumerSchemas, candidateSchemas)

	hooks := extraBaseHooks{Plugin: graphqlcontracts.New(), pair: compatibility_checker.ExtraPair{
		Resources:   []model.PersistedResource{consumer},
		Contract:    extraBaseContract(candidate),
		Base:        extraBaseContract(base),
		Counterpart: compatibility_checker.Counterpart{ParticipantName: reviewsConsumerName, Role: model.CounterpartConsumer},
	}}

	report := compatibility_checker.NewCompatibilityChecker(reviewsWithoutVerdict{}, []compatibility_checker.ProtocolHooks{hooks}).Check(
		context.Background(),
		&model.PersistedContract{ParticipantName: reviewsProviderName, Version: "2.0.0"},
		model.NewEnvironment(reviewsEnvironment),
		model.ResourceCounterparts{},
	)

	var breaks []extraBaseBreak
	for _, found := range report.Results[reviewsConsumerName].LiveBreaks {
		breaks = append(breaks, extraBaseBreak{found.Reason, found.Details["property"], found.Details["argument"]})
	}

	return breaks
}

// contactSchemas has a pet whose owner and vet are of the given types; the others are there to be referred to.
func contactSchemas(petSchema, owner, vet string) model.Schemas {
	phone := func(field model.Field) model.Schema {
		return model.Schema{"": {Type: model.ObjectType}, "phone": field}
	}

	return model.Schemas{
		petSchema:       {"": {Type: model.ObjectType}, "owner": {Ref: owner}, "vet": {Ref: vet}},
		"Contact":       phone(model.Field{Type: model.StringType}),
		"Reachable":     phone(model.Field{Type: model.StringType}),
		"MaybePhone":    phone(model.Field{Type: model.StringType, Nullable: true}),
		"NumberPhone":   phone(model.Field{Type: model.IntegerType}),
		"NoPhone":       {"": {Type: model.ObjectType}, "id": {Type: model.StringType}},
		"NoPhoneEither": {"": {Type: model.ObjectType}, "id": {Type: model.StringType}},
		"Friendly":      {"": {Type: model.ObjectType}, "phone": {Type: model.StringType}, "friend": {Ref: "Friendly"}},
		"Lonely":        {"": {Type: model.ObjectType}, "friend": {Ref: "Lonely"}},
	}
}

func TestExtraCounterpartsBase_OnlyTheBreaksTheBaseDoesNotHaveAtTheirPath_AreReported(t *testing.T) {
	missing := func(property string) extraBaseBreak {
		return extraBaseBreak{reason: model.ReasonPropertyMissingInProvider, property: property}
	}

	for name, scenario := range map[string]struct {
		consumer                                         string
		baseOwner, baseVet, candidateOwner, candidateVet string
		expected                                         []extraBaseBreak
	}{
		"another type loses the field the base already misses elsewhere": {
			baseOwner: "NoPhone", baseVet: "Reachable", candidateOwner: "NoPhone", candidateVet: "NoPhoneEither",
			expected: []extraBaseBreak{missing("$.vet.phone")},
		},
		"a field moves to the type the base already breaks elsewhere": {
			baseOwner: "NoPhone", baseVet: "Reachable", candidateOwner: "NoPhone", candidateVet: "NoPhone",
			expected: []extraBaseBreak{missing("$.vet.phone")},
		},
		"a nullable field is removed": {
			baseOwner: "Reachable", baseVet: "MaybePhone", candidateOwner: "Reachable", candidateVet: "NoPhone",
			expected: []extraBaseBreak{missing("$.vet.phone")},
		},
		"both types lose the field": {
			baseOwner: "Reachable", baseVet: "Reachable", candidateOwner: "NoPhone", candidateVet: "NoPhoneEither",
			expected: []extraBaseBreak{missing("$.owner.phone"), missing("$.vet.phone")},
		},
		"one type used twice loses the field, once": {
			baseOwner: "Reachable", baseVet: "Reachable", candidateOwner: "NoPhone", candidateVet: "NoPhone",
			expected: []extraBaseBreak{missing("$.owner.phone")},
		},
		"a recursive type loses the field the base already misses elsewhere": {
			consumer:  "Friendly",
			baseOwner: "Lonely", baseVet: "Friendly", candidateOwner: "Lonely", candidateVet: "Lonely",
			expected: []extraBaseBreak{missing("$.vet.phone")},
		},
		"the broken type is renamed": {
			baseOwner: "NoPhone", baseVet: "Reachable", candidateOwner: "NoPhoneEither", candidateVet: "Reachable",
		},
		"the broken type is fixed in one place and stays in the other": {
			baseOwner: "NoPhone", baseVet: "NoPhone", candidateOwner: "Reachable", candidateVet: "NoPhone",
		},
		"nothing changes": {
			baseOwner: "NumberPhone", baseVet: "MaybePhone", candidateOwner: "NumberPhone", candidateVet: "MaybePhone",
		},
	} {
		t.Run(name, func(t *testing.T) {
			consumer := scenario.consumer
			if consumer == "" {
				consumer = "Contact"
			}

			assert.Equal(t, scenario.expected, extraBreaksOverBase(
				contactSchemas("Pet", consumer, consumer),
				contactSchemas("Query:pet:returns", scenario.baseOwner, scenario.baseVet),
				contactSchemas("Query:pet:returns", scenario.candidateOwner, scenario.candidateVet),
			))
		})
	}
}

func argumentSchemas(petSchema, ownerArguments, vetArguments string) model.Schemas {
	return model.Schemas{
		petSchema: {
			"":      {Type: model.ObjectType},
			"owner": {Type: model.StringType, Arguments: ownerArguments},
			"vet":   {Type: model.StringType, Arguments: vetArguments},
		},
		"Language":         {"": {Type: model.ObjectType}, "language": {Type: model.StringType}},
		"NoLanguage":       {"": {Type: model.ObjectType}},
		"NoLanguageEither": {"": {Type: model.ObjectType}},
	}
}

func TestExtraCounterpartsBase_AnArgumentTheConsumerSends_BreaksOnlyWhereTheBaseTookIt(t *testing.T) {
	for name, scenario := range map[string]struct {
		candidateOwner, candidateVet string
		expected                     []extraBaseBreak
	}{
		"another field stops taking it": {
			candidateOwner: "NoLanguage", candidateVet: "NoLanguageEither",
			expected: []extraBaseBreak{{reason: model.ReasonPropertyMissingInProvider, property: "$.vet", argument: "language"}},
		},
		"the arguments that never took it are renamed": {
			candidateOwner: "NoLanguageEither", candidateVet: "Language",
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, scenario.expected, extraBreaksOverBase(
				argumentSchemas("Pet", "Language", "Language"),
				argumentSchemas("Query:pet:returns", "NoLanguage", "Language"),
				argumentSchemas("Query:pet:returns", scenario.candidateOwner, scenario.candidateVet),
			))
		})
	}
}

func TestExtraCounterpartsBase_AResourceTheBaseNeverHad_IsNotReported(t *testing.T) {
	consumer, _ := reviewsResources(contactSchemas("Pet", "Contact", "Contact"), nil)
	empty := &model.PersistedContract{Resources: map[string]model.PersistedResource{}}

	hooks := extraBaseHooks{Plugin: graphqlcontracts.New(), pair: compatibility_checker.ExtraPair{
		Resources:   []model.PersistedResource{consumer},
		Contract:    empty,
		Base:        empty,
		Counterpart: compatibility_checker.Counterpart{ParticipantName: reviewsConsumerName, Role: model.CounterpartConsumer},
	}}

	report := compatibility_checker.NewCompatibilityChecker(reviewsWithoutVerdict{}, []compatibility_checker.ProtocolHooks{hooks}).Check(
		context.Background(),
		&model.PersistedContract{ParticipantName: reviewsProviderName, Version: "2.0.0"},
		model.NewEnvironment(reviewsEnvironment),
		model.ResourceCounterparts{},
	)

	assert.True(t, report.Deployable())
}
