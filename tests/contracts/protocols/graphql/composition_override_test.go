package graphql_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/mapper/declarationmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

const overrideLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.7", import: ["@key", "@shareable", "@override"])
`

var overrideGraph = protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
	"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
}}

func overrideMember(t *testing.T, name, version, sdl string) *model.PersistedContract {
	t.Helper()

	declarations, _, readErr := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: name + ".graphqls", Content: overrideLink + sdl}}, overrideGraph)
	require.NoError(t, readErr)

	catalogued := protocol.Declarations{Resources: declarations.Resources}
	for _, schema := range declarations.Schemas {
		catalogued.AddSchema(schema)
	}

	extension, violations := graphqlcontracts.New().MergeExtensions(declarations.ExtensionPieces["graphql"])
	require.Empty(t, violations)

	return &model.PersistedContract{
		ParticipantName: name,
		Version:         version,
		Schemas:         declarationmapper.ToSchemaModels(catalogued),
		Extensions:      map[string]any{"graphql": extension},
	}
}

func overrideErrors(subgraphs ...*model.PersistedContract) []string {
	_, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)

	return errors
}

func overrideLeftOut(t *testing.T, subgraphs ...*model.PersistedContract) []graphqlcontracts.LeftOut {
	t.Helper()

	_, leftOut, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)
	require.Empty(t, errors)

	return leftOut
}

const overrideAPISDL = `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
  rating: Int
}
`

const overrideReviewsSDL = `
type Pet @key(fields: "id"%s) {
  id: ID!
  rating: Int%s
}
`

func TestToComposedGraph_AFieldTakenOverWithOverride_ComposesWithoutShareable(t *testing.T) {
	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		overrideMember(t, "petstore_api", "1.4.0", overrideAPISDL),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, "", ` @override(from: "petstore_api")`)),
	})
	require.Empty(t, errors)

	assert.Equal(t, model.Schema{
		"":       {Type: "object"},
		"id":     {Type: "string", Scalar: "ID"},
		"name":   {Type: "string"},
		"rating": {Type: "integer", Nullable: true},
	}, composed.Schemas["graphql"]["Pet"])
}

func TestToComposedGraph_AFieldTakenOverWithOverride_IsResolvedOnlyByTheSubgraphThatTakesIt(t *testing.T) {
	leftOut := overrideLeftOut(t,
		overrideMember(t, "petstore_api", "1.4.0", overrideAPISDL),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, ", resolvable: false", ` @override(from: "petstore_api")`)),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.rating", Cause: "query pet.rating can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
	}, leftOut)
}

func TestToComposedGraph_ARootFieldTakenOverWithOverride_StartsItsQueriesInTheSubgraphThatTakesIt(t *testing.T) {
	leftOut := overrideLeftOut(t,
		overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\", resolvable: false) {\n  id: ID!\n  name: String!\n}\n"),
		overrideMember(t, "petstore_reviews", "2.0.0", "type Query {\n  pet(id: ID!): Pet @override(from: \"petstore_api\")\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n}\n"),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.name", Cause: "query pet.name can't be resolved: no resolvable @key leads from petstore_reviews 2.0.0 to petstore_api 1.4.0 on Pet"},
	}, leftOut)
}

func overrideComposedPet(t *testing.T, subgraphs ...*model.PersistedContract) model.Schema {
	t.Helper()

	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)
	require.Empty(t, errors)

	return composed.Schemas["graphql"]["Pet"]
}

func TestToComposedGraph_AnOverrideFromItsOwnSubgraph_IsIgnoredAndTheFieldStaysWithIt(t *testing.T) {
	pet := overrideComposedPet(t,
		overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n}\n"),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, "", `! @override(from: "petstore_reviews")`)),
	)

	assert.Equal(t, model.Field{Type: "integer"}, pet["rating"])
}

func TestToComposedGraph_TwoSubgraphsOverridingAFieldFromEachOther_ShareItWithTheJoinedType(t *testing.T) {
	pet := overrideComposedPet(t,
		overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n  rating: Int @override(from: \"petstore_reviews\")\n}\n"),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, "", `! @override(from: "petstore_api")`)),
	)

	assert.Equal(t, model.Field{Type: "integer", Nullable: true}, pet["rating"])
}

func TestToComposedGraph_AChainOfOverrides_LeavesTheFieldToItsLastSubgraph(t *testing.T) {
	pet := overrideComposedPet(t,
		overrideMember(t, "petstore_api", "1.4.0", overrideAPISDL),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, "", ` @override(from: "petstore_api")`)),
		overrideMember(t, "petstore_ratings", "1.0.0", "type Pet @key(fields: \"id\") {\n  id: ID!\n  rating: Int! @override(from: \"petstore_reviews\")\n}\n"),
	)

	assert.Equal(t, model.Field{Type: "integer"}, pet["rating"])
}

func TestToComposedGraph_AnOverrideIntoACycleOfOverrides_TakesTheFieldFromTheOverriddenSubgraphOnly(t *testing.T) {
	pet := overrideComposedPet(t,
		overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n  rating: Int! @override(from: \"petstore_reviews\")\n}\n"),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, "", ` @override(from: "petstore_ratings")`)),
		overrideMember(t, "petstore_ratings", "1.0.0", "type Pet @key(fields: \"id\") {\n  id: ID!\n  rating: Int! @override(from: \"petstore_reviews\")\n}\n"),
	)

	assert.Equal(t, model.Field{Type: "integer"}, pet["rating"])
}

func TestToComposedGraph_AnOverrideFromASubgraphOutOfTheGraph_IsIgnoredAndTheMembersShareTheFieldWithTheJoinedType(t *testing.T) {
	pet := overrideComposedPet(t,
		overrideMember(t, "petstore_api", "1.4.0", overrideAPISDL),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, "", `! @override(from: "petstore_legacy")`)),
	)

	assert.Equal(t, model.Field{Type: "integer", Nullable: true}, pet["rating"])
}

func TestToComposedGraph_TheSoleResolverOfAField_ComposesWithOrWithoutAnOverrideFromASubgraphOutOfTheGraph(t *testing.T) {
	for _, override := range []string{"", ` @override(from: "petstore_legacy")`} {
		_, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
			overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n}\n"),
			overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, "", override)),
		})

		assert.Empty(t, errors, override)
	}
}

const overrideBillingSDL = "type Bill @key(fields: \"id\") {\n  id: ID!\n  amount: Int! @override(from: %q)\n}\n"

func overridePaymentsAndBilling(t *testing.T, from string) []*model.PersistedContract {
	t.Helper()

	return []*model.PersistedContract{
		overrideMember(t, "petstore_payments", "1.0.0", "type Query {\n  bill(id: ID!): Bill\n}\n\ntype Bill @key(fields: \"id\") {\n  id: ID!\n  amount: Int!\n}\n"),
		overrideMember(t, "petstore_billing", "1.0.0", fmt.Sprintf(overrideBillingSDL, from)),
	}
}

func TestToComposedGraph_TheOverrideExampleOfApollosDocsFromTheParticipantName_Composes(t *testing.T) {
	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", overridePaymentsAndBilling(t, "petstore_payments"))
	require.Empty(t, errors)

	assert.Equal(t, model.Schema{"": {Type: "object"}, "id": {Type: "string", Scalar: "ID"}, "amount": {Type: "integer"}}, composed.Schemas["graphql"]["Bill"])
}

func TestToComposedGraph_TheOverrideExampleOfApollosDocsFromItsSubgraphName_TakesNothingOver(t *testing.T) {
	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", overridePaymentsAndBilling(t, "Payments"))
	require.Empty(t, errors)

	assert.Equal(t, model.Schema{"": {Type: "object"}, "id": {Type: "string", Scalar: "ID"}, "amount": {Type: "integer"}}, composed.Schemas["graphql"]["Bill"])
}

func TestToComposedGraph_ALabelledOverrideWithASideNoKeyLeadsTo_IsLeftOutOfItsRootField(t *testing.T) {
	cases := map[string]struct {
		apiRating     string
		reviewsRating string
	}{
		"the overriding side": {apiRating: "", reviewsRating: ` @override(from: "petstore_api", label: "percent(50)")`},
		"the overridden side": {apiRating: ` @override(from: "petstore_reviews", label: "percent(50)")`, reviewsRating: ""},
	}

	for title, tc := range cases {
		t.Run(title, func(t *testing.T) {
			leftOut := overrideLeftOut(t,
				overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n  rating: Int"+tc.apiRating+"\n}\n"),
				overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, ", resolvable: false", tc.reviewsRating)),
			)

			assert.Equal(t, []graphqlcontracts.LeftOut{
				{RootField: "Query.pet", Coordinate: "Pet.rating", Cause: "query pet.rating can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
			}, leftOut)
		})
	}
}

func TestToComposedGraph_AnOverrideWithoutALabelFromASubgraphNoKeyLeadsTo_Composes(t *testing.T) {
	leftOut := overrideLeftOut(t,
		overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n  rating: Int @override(from: \"petstore_reviews\")\n}\n"),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideReviewsSDL, ", resolvable: false", "")),
	)

	assert.Empty(t, leftOut)
}

const overrideNameSDL = "type Pet @key(fields: \"id\") {\n  id: ID!\n  name: %s\n}\n"

func TestToComposedGraph_AnOverride_TypesTheFieldAsTheOverriderOrBothSidesByItsLabel(t *testing.T) {
	cases := map[string]struct {
		override string
		name     model.Field
	}{
		"without a label": {override: `@override(from: "petstore_api")`, name: model.Field{Type: "string"}},
		"with a label":    {override: `@override(from: "petstore_api", label: "percent(50)")`, name: model.Field{Type: "string", Nullable: true}},
	}

	for title, tc := range cases {
		t.Run(title, func(t *testing.T) {
			pet := overrideComposedPet(t,
				overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\n"+fmt.Sprintf(overrideNameSDL, "String")),
				overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideNameSDL, "String! "+tc.override)),
			)

			assert.Equal(t, tc.name, pet["name"])
		})
	}
}

func TestToComposedGraph_ALabelledOverrideToAnotherType_DoesNotCompose(t *testing.T) {
	errors := overrideErrors(
		overrideMember(t, "petstore_api", "1.4.0", "type Query {\n  pet(id: ID!): Pet\n}\n\n"+fmt.Sprintf(overrideNameSDL, "String")),
		overrideMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(overrideNameSDL, `Int @override(from: "petstore_api", label: "percent(50)")`)),
	)

	assert.Equal(t, []string{"petstore_api 1.4.0 resolves Pet.name as String, but petstore_reviews 2.0.0 as Int"}, errors)
}
