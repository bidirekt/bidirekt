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

const contextsLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.8", import: ["@key", "@shareable", "@external", "@context", "@fromContext"])
`

var contextsGraph = protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
	"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
}}

func contextsMember(t *testing.T, name, version, sdl string) *model.PersistedContract {
	t.Helper()

	declarations, _, readErr := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: name + ".graphqls", Content: contextsLink + sdl}}, contextsGraph)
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

func contextsErrors(subgraphs ...*model.PersistedContract) []string {
	_, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)

	return errors
}

func contextsLeftOut(t *testing.T, subgraphs ...*model.PersistedContract) []graphqlcontracts.LeftOut {
	t.Helper()

	_, leftOut, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)
	require.Empty(t, errors)

	return leftOut
}

const contextsOwnerSDL = `
type Query {
  owner: Owner
%s
}

type Owner @key(fields: "id") @context(name: "owner") {
  id: ID!
  name: String!
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  greeting(name: String @fromContext(field: "$owner { name }")): String @shareable
}
`

func TestToComposedGraph_AnArgumentReadFromAContextSetAboveIt_Composes(t *testing.T) {
	leftOut := contextsLeftOut(t, contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "")))

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AFieldReachedWithoutTheContextItsArgumentReads_IsLeftOutOfItsRootField(t *testing.T) {
	composed, leftOut, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "  pet: Pet")),
	})
	require.Empty(t, errors)

	assert.NotContains(t, contextsReturnsCatalog(t, composed, "pet")["Pet"], "greeting")
	assert.Contains(t, contextsReturnsCatalog(t, composed, "owner")["Pet"], "greeting")

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.greeting", Cause: "query pet.greeting can't be resolved: petstore_api 1.4.0 fills an argument of Pet.greeting from the context owner, which no type above it in the query sets"},
	}, leftOut)
}

func TestToComposedGraph_AnArgumentContextualInOneSubgraphAndRequiredInAnother_DoesNotCompose(t *testing.T) {
	errors := contextsErrors(
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "")),
		contextsMember(t, "petstore_greetings", "2.0.0", "type Pet @key(fields: \"id\") {\n  id: ID!\n  greeting(name: String!): String @shareable\n}\n"),
	)

	assert.Equal(t, []string{"petstore_greetings 2.0.0 requires Pet.greeting(name:), which petstore_api 1.4.0 fills from a context with @fromContext"}, errors)
}

func TestToComposedGraph_AnArgumentContextualInOneSubgraphAndOptionalInAnother_LeavesTheAPI(t *testing.T) {
	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "")),
		contextsMember(t, "petstore_greetings", "2.0.0", "type Pet @key(fields: \"id\") {\n  id: ID!\n  greeting(name: String): String @shareable\n}\n"),
	})
	require.Empty(t, errors)

	assert.Equal(t, model.Field{Type: "string", Nullable: true}, composed.Schemas["graphql"]["Pet"]["greeting"])
	assert.NotContains(t, composed.Schemas["graphql"], "Pet:greeting:arguments")
}

func TestToComposedGraph_ARootFieldReadingAContext_LeavesTheGraph(t *testing.T) {
	composed, leftOut, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, `  greeting(name: String @fromContext(field: "$owner { name }")): String`)),
	})
	require.Empty(t, errors)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.greeting", Coordinate: "Query.greeting", Cause: "query greeting can't be resolved: petstore_api 1.4.0 fills an argument of Query.greeting from the context owner, which no type above it in the query sets"},
	}, leftOut)

	var fields []string
	for _, resource := range composed.Resources {
		fields = append(fields, resource.Identity.(graphqlmodel.Identity).Field)
	}

	assert.ElementsMatch(t, []string{"owner", "owner"}, fields)
}

func contextsReturnsCatalog(t *testing.T, composed *model.PersistedContract, field string) model.Schemas {
	t.Helper()

	for _, resource := range composed.Resources {
		identity := resource.Identity.(graphqlmodel.Identity)
		if identity.Field == field && identity.Interaction == graphqlmodel.ReturnsInteraction {
			return resource.Schemas["graphql"]
		}
	}

	require.Failf(t, "no returns resource", "for %s", field)

	return nil
}

const contextsOwnerAPISDL = `
type Query {
  owner: Owner
}

type Owner @key(fields: "id"%s) {
  id: ID!
  name: String!
}
`

const contextsGreetingsSDL = `
type Owner @key(fields: "id") @context(name: "owner") {
  id: ID!
  name: String! @external
  pet: Pet
}

type Pet {
  id: ID!
  greeting(name: String @fromContext(field: "$owner { name }")): String
}
`

func TestToComposedGraph_AContextWhoseSelectionAKeyLeadsTo_Composes(t *testing.T) {
	leftOut := contextsLeftOut(t,
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerAPISDL, "")),
		contextsMember(t, "petstore_greetings", "2.0.0", contextsGreetingsSDL),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AContextWhoseSelectionNoKeyLeadsTo_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := contextsLeftOut(t,
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerAPISDL, ", resolvable: false")),
		contextsMember(t, "petstore_greetings", "2.0.0", contextsGreetingsSDL),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.owner", Coordinate: "Pet.greeting", Cause: `query owner.pet.greeting can't be resolved: no resolvable @key leads from petstore_greetings 2.0.0 to what its @fromContext(field: "$owner { name }") selects on Owner`},
	}, leftOut)
}

func TestToComposedGraph_AFromContextThatSelectsNoValidFieldSet_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := contextsLeftOut(t, contextsMember(t, "petstore_api", "1.4.0", `
type Query {
  owner: Owner
}

type Owner @key(fields: "id") @context(name: "owner") {
  id: ID!
  name: String!
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  greeting(name: String @fromContext(field: "$owner { name")): String @shareable
}
`))

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.owner", Coordinate: "Pet.greeting", Cause: `query owner.pet.greeting can't be resolved: the @fromContext(field: "$owner { name") of petstore_api 1.4.0 doesn't select a valid field set`},
	}, leftOut)
}
