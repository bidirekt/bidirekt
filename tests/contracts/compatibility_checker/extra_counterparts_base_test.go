package compatibility_checker_test

import (
	"context"
	"testing"

	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

const (
	extraBaseConsumer     = "petstore_web"
	extraBaseGraph        = "petstore_graph"
	extraBaseProviderHash = "petstore_graph-query-pet-returns"
)

type extraBaseWithoutVerdict struct{}

func (this extraBaseWithoutVerdict) GetVerdict(context.Context, int64, int64) (*model.CompatibilityVerdict, bool) {
	return nil, false
}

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

func extraBaseResource(participant string, direction model.Direction, namespace, schemaName string, schemas model.Schemas) model.PersistedResource {
	return model.PersistedResource{
		Resource: model.Resource{
			ParticipantName: participant,
			Direction:       direction,
			Protocol:        graphqlmodel.Protocol,
			Body:            model.Output,
			Identity:        graphqlmodel.Identity{Operation: graphqlmodel.QueryOperation, Field: "pet", Interaction: graphqlmodel.ReturnsInteraction},
			Bodies:          []model.ResourceBody{{Source: participant, Namespace: namespace, SchemaName: null.StringFrom(schemaName)}},
		},
		ProviderHash: extraBaseProviderHash,
		Schemas:      map[string]model.Schemas{namespace: schemas},
	}
}

func extraBaseConsumerResource(schemas model.Schemas) model.PersistedResource {
	resource := extraBaseResource(extraBaseConsumer, model.Consumes, model.YAMLNamespace, "Pet", schemas)
	resource.ConsumedProvider = null.StringFrom(extraBaseGraph)
	resource.ConsumerHash = null.StringFrom("petstore_web-" + extraBaseProviderHash)

	return resource
}

func extraBaseContract(schemas model.Schemas) *model.PersistedContract {
	return &model.PersistedContract{Resources: map[string]model.PersistedResource{
		extraBaseProviderHash: extraBaseResource(extraBaseGraph, model.Provides, graphqlmodel.Namespace, "Query:pet:returns", schemas),
	}}
}

func extraBaseReport(consumerSchemas model.Schemas, base, candidate *model.PersistedContract) *compatibility_checker.ContractCompatibilityReport {
	hooks := extraBaseHooks{Plugin: graphqlcontracts.New(), pair: compatibility_checker.ExtraPair{
		Resources:   []model.PersistedResource{extraBaseConsumerResource(consumerSchemas)},
		Contract:    candidate,
		Base:        base,
		Counterpart: compatibility_checker.Counterpart{ParticipantName: extraBaseConsumer, Role: model.CounterpartConsumer},
	}}

	return compatibility_checker.NewCompatibilityChecker(extraBaseWithoutVerdict{}, []compatibility_checker.ProtocolHooks{hooks}).Check(
		context.Background(),
		&model.PersistedContract{ParticipantName: "petstore_api", Version: "2.0.0"},
		model.NewEnvironment("production"),
		model.ResourceCounterparts{},
	)
}

func extraBreaksOverBase(consumerSchemas, baseSchemas, candidateSchemas model.Schemas) []extraBaseBreak {
	report := extraBaseReport(consumerSchemas, extraBaseContract(baseSchemas), extraBaseContract(candidateSchemas))

	var breaks []extraBaseBreak
	for _, found := range report.Results[extraBaseConsumer].LiveBreaks {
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
		petSchema:                 {"": {Type: model.ObjectType}, "owner": {Ref: owner}, "vet": {Ref: vet}},
		"Contact":                 phone(model.Field{Type: model.StringType}),
		"Reachable":               phone(model.Field{Type: model.StringType}),
		"MaybePhone":              phone(model.Field{Type: model.StringType, Nullable: true}),
		"NumberPhone":             phone(model.Field{Type: model.IntegerType}),
		"NumberPhoneEither":       phone(model.Field{Type: model.IntegerType}),
		"MaybeNumberPhone":        phone(model.Field{Type: model.IntegerType, Nullable: true}),
		"NumberListPhone":         phone(model.Field{Ref: "Numbers"}),
		"ObjectPhone":             phone(model.Field{Ref: "PhoneNumber"}),
		"DatePhone":               phone(model.Field{Type: model.ScalarType, Scalar: "Date"}),
		"MoneyPhone":              phone(model.Field{Type: model.ScalarType, Scalar: "Money"}),
		"Numbers":                 {"": {Type: model.ArrayType}, "[]": {Type: model.IntegerType}},
		"SharedNumberPhone":       phone(model.Field{Ref: "Number"}),
		"SharedNumberPhoneEither": phone(model.Field{Ref: "Number"}),
		"MaybeSharedNumberPhone":  phone(model.Field{Ref: "Number", Nullable: true}),
		"Number":                  {"": {Type: model.IntegerType}},
		"PhoneNumber":             {"": {Type: model.ObjectType}, "digits": {Type: model.StringType}},
		"NoPhone":                 {"": {Type: model.ObjectType}, "id": {Type: model.StringType}},
		"NoPhoneEither":           {"": {Type: model.ObjectType}, "id": {Type: model.StringType}},
		"Friendly":                {"": {Type: model.ObjectType}, "phone": {Type: model.StringType}, "friend": {Ref: "Friendly"}},
		"Lonely":                  {"": {Type: model.ObjectType}, "friend": {Ref: "Lonely"}},
	}
}

func TestExtraCounterpartsBase_OnlyTheBreaksTheBaseDoesNotHaveAtTheirPath_AreReported(t *testing.T) {
	missing := func(property string) extraBaseBreak {
		return extraBaseBreak{reason: model.ReasonPropertyMissingInProvider, property: property}
	}

	mismatch := func(property string) extraBaseBreak {
		return extraBaseBreak{reason: model.ReasonPropertyTypeMismatch, property: property}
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
		"a mismatched number becomes an object": {
			baseOwner: "Reachable", baseVet: "NumberPhone", candidateOwner: "Reachable", candidateVet: "ObjectPhone",
			expected: []extraBaseBreak{mismatch("$.vet.phone")},
		},
		"a mismatched number becomes a list": {
			baseOwner: "Reachable", baseVet: "NumberPhone", candidateOwner: "Reachable", candidateVet: "NumberListPhone",
			expected: []extraBaseBreak{mismatch("$.vet.phone")},
		},
		"a mismatched scalar becomes another": {
			baseOwner: "Reachable", baseVet: "DatePhone", candidateOwner: "Reachable", candidateVet: "MoneyPhone",
			expected: []extraBaseBreak{mismatch("$.vet.phone")},
		},
		"a mismatched number becomes nullable": {
			baseOwner: "Reachable", baseVet: "NumberPhone", candidateOwner: "Reachable", candidateVet: "MaybeNumberPhone",
			expected: []extraBaseBreak{mismatch("$.vet.phone")},
		},
		"a mismatched type changes only at the second path": {
			baseOwner: "SharedNumberPhone", baseVet: "SharedNumberPhoneEither", candidateOwner: "SharedNumberPhone", candidateVet: "MaybeSharedNumberPhone",
			expected: []extraBaseBreak{mismatch("$.vet.phone")},
		},
		"the type with the mismatched number is renamed": {
			baseOwner: "Reachable", baseVet: "NumberPhone", candidateOwner: "Reachable", candidateVet: "NumberPhoneEither",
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
		baseVet, candidateOwner, candidateVet string
		expected                              []extraBaseBreak
	}{
		"another field stops taking it": {
			baseVet: "Language", candidateOwner: "NoLanguage", candidateVet: "NoLanguageEither",
			expected: []extraBaseBreak{{reason: model.ReasonPropertyMissingInProvider, property: "$.vet", argument: "language"}},
		},
		"another field moves to the arguments that never took it": {
			baseVet: "Language", candidateOwner: "NoLanguage", candidateVet: "NoLanguage",
			expected: []extraBaseBreak{{reason: model.ReasonPropertyMissingInProvider, property: "$.vet", argument: "language"}},
		},
		"one field starts taking it and the other still does not": {
			baseVet: "NoLanguage", candidateOwner: "Language", candidateVet: "NoLanguage",
		},
		"the arguments that never took it are renamed": {
			baseVet: "Language", candidateOwner: "NoLanguageEither", candidateVet: "Language",
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, scenario.expected, extraBreaksOverBase(
				argumentSchemas("Pet", "Language", "Language"),
				argumentSchemas("Query:pet:returns", "NoLanguage", scenario.baseVet),
				argumentSchemas("Query:pet:returns", scenario.candidateOwner, scenario.candidateVet),
			))
		})
	}
}

func TestExtraCounterpartsBase_AResourceTheBaseNeverHad_IsNotReported(t *testing.T) {
	empty := &model.PersistedContract{Resources: map[string]model.PersistedResource{}}

	assert.True(t, extraBaseReport(contactSchemas("Pet", "Contact", "Contact"), empty, empty).Deployable())
}

func TestExtraCounterpartsBase_ANumberSentToAnIDThatBecomesAString_IsReported(t *testing.T) {
	sentTo := func(petSchema string, code model.Field) model.Schemas {
		return model.Schemas{
			petSchema:      {"": {Type: model.ObjectType}, "vet": {Type: model.StringType, Arguments: "VetArguments"}},
			"VetArguments": {"": {Type: model.ObjectType}, "code": code},
		}
	}

	number := sentTo("Pet", model.Field{Type: model.NumberType})
	id := sentTo("Query:pet:returns", model.Field{Type: model.StringType, Scalar: "ID"})
	text := sentTo("Query:pet:returns", model.Field{Type: model.StringType})

	assert.Equal(t, []extraBaseBreak{{reason: model.ReasonPropertyTypeMismatch, property: "$.vet", argument: "code"}}, extraBreaksOverBase(number, id, text))
	assert.Empty(t, extraBreaksOverBase(number, id, id))
}

func TestExtraCounterpartsBase_ATextSentToAnEnumThatBecomesAnother_IsReported(t *testing.T) {
	sentTo := func(petSchema, status string) model.Schemas {
		return model.Schemas{
			petSchema:      {"": {Type: model.ObjectType}, "vet": {Type: model.StringType, Arguments: "VetArguments"}},
			"VetArguments": {"": {Type: model.ObjectType}, "status": {Ref: status}},
			"Text":         {"": {Type: model.StringType}},
			"Status":       {"": {Type: model.EnumType, Members: []string{"AVAILABLE", "SOLD"}}},
			"Availability": {"": {Type: model.EnumType, Members: []string{"IN_STOCK", "OUT"}}},
		}
	}

	text := sentTo("Pet", "Text")
	status := sentTo("Query:pet:returns", "Status")

	assert.Equal(t, []extraBaseBreak{{reason: model.ReasonPropertyTypeMismatch, property: "$.vet", argument: "status"}},
		extraBreaksOverBase(text, status, sentTo("Query:pet:returns", "Availability")))
	assert.Empty(t, extraBreaksOverBase(text, status, status))
}

func membersLostOverBase(consumerSchemas, baseSchemas, candidateSchemas model.Schemas) []string {
	report := extraBaseReport(consumerSchemas, extraBaseContract(baseSchemas), extraBaseContract(candidateSchemas))

	var members []string
	for _, found := range report.Results[extraBaseConsumer].LiveBreaks {
		members = append(members, found.Details["member"])
	}

	return members
}

func TestExtraCounterpartsBase_AMemberTheBaseAlreadyMisses_IsNotReportedWithTheOnesTheCandidateLoses(t *testing.T) {
	enumOf := func(petSchema string, members ...string) model.Schemas {
		return model.Schemas{petSchema: {"": {Type: model.ObjectType}, "status": {Type: model.EnumType, Members: members}}}
	}
	unionOf := func(petSchema string, members ...string) model.Schemas {
		union := model.Schema{"": {Type: model.UnionType}}
		schemas := model.Schemas{petSchema: {"": {Type: model.ObjectType}, "owner": {Ref: "Owner"}}, "Owner": union}

		for _, member := range members {
			union[model.MemberSegment(member)] = model.Field{Ref: member}
			schemas[member] = model.Schema{"": {Type: model.ObjectType}, "id": {Type: model.StringType}}
		}

		return schemas
	}

	for name, schemasOf := range map[string]func(petSchema string, members ...string) model.Schemas{"enum": enumOf, "union": unionOf} {
		t.Run(name, func(t *testing.T) {
			consumer := schemasOf("Pet", "Clinic", "Person", "Shelter")
			base := schemasOf("Query:pet:returns", "Clinic", "Person")

			assert.Equal(t, []string{"Person"}, membersLostOverBase(consumer, base, schemasOf("Query:pet:returns", "Clinic")))
			assert.Empty(t, membersLostOverBase(consumer, base, base))
		})
	}
}

func TestExtraCounterpartsBase_ARecursiveTypeTheCandidateAdds_BreaksOnce(t *testing.T) {
	consumer := contactSchemas("Pet", "Friendly", "Friendly")
	candidate := contactSchemas("Query:pet:returns", "Lonely", "Lonely")
	base := contactSchemas("Query:pet:returns", "Lonely", "Lonely")
	delete(base["Query:pet:returns"], "owner")
	delete(base["Query:pet:returns"], "vet")

	assert.Equal(t, []extraBaseBreak{{reason: model.ReasonPropertyMissingInProvider, property: "$.owner.phone"}}, extraBreaksOverBase(consumer, base, candidate))
}
