package graphql_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/broker/internal/contracts/mapper/fragmentmapper"
	"github.com/bidirekt/broker/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/broker/internal/contracts/protocols/graphql"
	"github.com/bidirekt/broker/internal/model"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
)

const contextsLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.8", import: ["@key", "@shareable", "@external", "@context", "@fromContext"])
`

var contextsGraph = protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
	"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
}}

func contextsMember(t *testing.T, name, version, sdl string) *model.PersistedContract {
	t.Helper()

	declarations, readErr := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: name + ".graphqls", Content: contextsLink + sdl}}, contextsGraph)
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
		Schemas:         fragmentmapper.ToSchemaModels(catalogued),
		Extensions:      map[string]any{"graphql": extension},
	}
}

func contextsErrors(subgraphs ...*model.PersistedContract) []string {
	_, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)

	return errors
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
	errors := contextsErrors(contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "")))

	assert.Empty(t, errors)
}

func TestToComposedGraph_AFieldReachedWithoutTheContextItsArgumentReads_CannotBeResolved(t *testing.T) {
	errors := contextsErrors(contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "  pet: Pet")))

	assert.Equal(t, []string{"query pet.greeting can't be resolved: petstore_api 1.4.0 fills an argument of Pet.greeting from the context owner, which no type above it in the query sets"}, errors)
}

func TestToComposedGraph_AnArgumentContextualInOneSubgraphAndRequiredInAnother_DoesNotCompose(t *testing.T) {
	errors := contextsErrors(
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "")),
		contextsMember(t, "petstore_greetings", "2.0.0", "type Pet @key(fields: \"id\") {\n  id: ID!\n  greeting(name: String!): String @shareable\n}\n"),
	)

	assert.Equal(t, []string{"petstore_greetings 2.0.0 requires Pet.greeting(name:), which petstore_api 1.4.0 fills from a context with @fromContext"}, errors)
}

func TestToComposedGraph_AnArgumentContextualInOneSubgraphAndOptionalInAnother_LeavesTheAPI(t *testing.T) {
	composed, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerSDL, "")),
		contextsMember(t, "petstore_greetings", "2.0.0", "type Pet @key(fields: \"id\") {\n  id: ID!\n  greeting(name: String): String @shareable\n}\n"),
	})
	require.Empty(t, errors)

	assert.Equal(t, model.Field{Type: "string", Nullable: true}, composed.Schemas["graphql"]["Pet"]["greeting"])
	assert.NotContains(t, composed.Schemas["graphql"], "Pet:greeting:arguments")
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
	errors := contextsErrors(
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerAPISDL, "")),
		contextsMember(t, "petstore_greetings", "2.0.0", contextsGreetingsSDL),
	)

	assert.Empty(t, errors)
}

func TestToComposedGraph_AContextWhoseSelectionNoKeyLeadsTo_CannotBeResolved(t *testing.T) {
	errors := contextsErrors(
		contextsMember(t, "petstore_api", "1.4.0", fmt.Sprintf(contextsOwnerAPISDL, ", resolvable: false")),
		contextsMember(t, "petstore_greetings", "2.0.0", contextsGreetingsSDL),
	)

	assert.Equal(t, []string{`query owner.pet.greeting can't be resolved: no resolvable @key leads from petstore_greetings 2.0.0 to what its @fromContext(field: "$owner { name }") selects on Owner`}, errors)
}

func TestToComposedGraph_AFromContextThatSelectsNoValidFieldSet_CannotBeResolved(t *testing.T) {
	errors := contextsErrors(contextsMember(t, "petstore_api", "1.4.0", `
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

	assert.Equal(t, []string{`query owner.pet.greeting can't be resolved: the @fromContext(field: "$owner { name") of petstore_api 1.4.0 doesn't select a valid field set`}, errors)
}
