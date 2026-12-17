package graphql_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/mapper/declarationmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

var federation1Graph = protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
	"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
}}

func federation1Member(t *testing.T, name, version, sdl string) *model.PersistedContract {
	t.Helper()

	declarations, _, readErr := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: name + ".graphqls", Content: sdl}}, federation1Graph)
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

const composedFederation1APISDL = `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
}
`

const composedFederation1ReviewsSDL = `
extend type Pet @key(fields: "id") {
  id: ID! @external
  name: String!
  reviews: [String!]!
}
`

func TestToComposedGraph_TwoFederation1SubgraphsResolvingTheSameField_Compose(t *testing.T) {
	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		federation1Member(t, "petstore_api", "1.4.0", composedFederation1APISDL),
		federation1Member(t, "petstore_reviews", "2.0.0", composedFederation1ReviewsSDL),
	})
	require.Empty(t, errors)

	assert.Equal(t, model.Schema{
		"":          {Type: "object"},
		"id":        {Type: "string", Scalar: "ID"},
		"name":      {Type: "string"},
		"reviews":   {Type: "array"},
		"reviews[]": {Type: "string"},
	}, composed.Schemas["graphql"]["Pet"])
}
