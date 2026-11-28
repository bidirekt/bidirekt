package graphql_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/broker/internal/contracts/mapper/fragmentmapper"
	"github.com/bidirekt/broker/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/broker/internal/contracts/protocols/graphql"
	"github.com/bidirekt/broker/internal/model"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
)

const federationRulesLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@external", "@override", "@inaccessible", "@interfaceObject", "@provides", "@requires"])
`

func federationRulesMember(t *testing.T, name, sdl string) *model.PersistedContract {
	t.Helper()

	graph := protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
		"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
	}}

	declarations, readErr := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: name + ".graphqls", Content: federationRulesLink + sdl}}, graph)
	require.NoError(t, readErr)
	require.Empty(t, declarations.Violations)

	catalogued := protocol.Declarations{Resources: declarations.Resources}
	for _, schema := range declarations.Schemas {
		catalogued.AddSchema(schema)
	}

	extension, violations := graphqlcontracts.New().MergeExtensions(declarations.ExtensionPieces["graphql"])
	require.Empty(t, violations)

	return &model.PersistedContract{
		ParticipantName: name,
		Version:         "1.0.0",
		Schemas:         fragmentmapper.ToSchemaModels(catalogued),
		Extensions:      map[string]any{"graphql": extension},
	}
}

func TestToComposedGraph_EachFederationRule_FailsWithItsCodeAndTheSubgraphsThatBreakIt(t *testing.T) {
	cases := map[string]struct {
		api      string
		reviews  string
		expected []graphqlcontracts.CompositionError
	}{
		"a graph without a query": {
			api:      "type Pet @key(fields: \"id\") { id: ID! }\n",
			expected: []graphqlcontracts.CompositionError{{Code: "NO_QUERIES", Message: "petstore_graph has no query: no subgraph declares one, not petstore_api 1.0.0"}},
		},
		"an @interfaceObject no subgraph defines as an interface": {
			api: "type Query { pet: Pet }\ntype Pet @key(fields: \"id\") @interfaceObject { id: ID! }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "INTERFACE_OBJECT_USAGE_ERROR", Message: "petstore_api 1.0.0 marks Pet @interfaceObject, but no subgraph defines the interface Pet",
			}},
		},
		"an @interfaceObject's subgraph defining an implementation": {
			api:     "type Query { animal: Animal }\ninterface Animal @key(fields: \"id\") { id: ID! }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! }\n",
			reviews: "type Animal @key(fields: \"id\") @interfaceObject { id: ID! rating: Int }\ntype Dog @key(fields: \"id\") { id: ID! }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "INTERFACE_OBJECT_USAGE_ERROR", Message: "petstore_reviews 1.0.0 marks Animal @interfaceObject, but defines its implementation Dog",
			}},
		},
		"an @external of another type than the field": {
			api:     "type Query { pet: Pet @provides(fields: \"name\") }\ntype Pet @key(fields: \"id\") { id: ID! name: Int @external }\n",
			reviews: "type Pet @key(fields: \"id\") { id: ID! name: String @shareable }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "EXTERNAL_TYPE_MISMATCH", Message: "petstore_api 1.0.0 marks Pet.name @external as Int, but petstore_reviews 1.0.0 resolves it as String",
			}},
		},
		"an @external without an argument of the field": {
			api:     "type Query { pet: Pet @provides(fields: \"name\") }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n",
			reviews: "type Pet @key(fields: \"id\") { id: ID! name(locale: String): String @shareable }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "EXTERNAL_ARGUMENT_MISSING", Message: "petstore_api 1.0.0 marks Pet.name @external without its argument locale, which petstore_reviews 1.0.0 declares",
			}},
		},
		"an @external whose argument is of another type": {
			api:     "type Query { pet: Pet }\ntype Pet @key(fields: \"id\") { id: ID! name(locale: Int): String @external label: String @requires(fields: \"name(locale: 1)\") }\n",
			reviews: "type Pet @key(fields: \"id\") { id: ID! name(locale: String): String }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "EXTERNAL_ARGUMENT_TYPE_MISMATCH", Message: "petstore_api 1.0.0 marks Pet.name @external with locale as Int, but petstore_reviews 1.0.0 takes it as String",
			}},
		},
		"an @override of a field its origin @provides": {
			api:     "type Query { pet: Pet @provides(fields: \"name\") @shareable }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n",
			reviews: "type Query { pet: Pet @override(from: \"petstore_api\") @shareable }\ntype Pet @key(fields: \"id\") { id: ID! name: String @shareable }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "OVERRIDE_COLLISION_WITH_ANOTHER_DIRECTIVE", Message: "petstore_reviews 1.0.0 overrides Query.pet from petstore_api 1.0.0, which marks it @provides",
			}},
		},
		"an interface's resolvable @key in a subgraph lacking an implementation": {
			api:     "type Query { animal: Animal }\ninterface Animal @key(fields: \"id\") { id: ID! }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! }\n",
			reviews: "type Query { cats: [Cat] }\ninterface Animal @key(fields: \"id\", resolvable: false) { id: ID! }\ntype Cat implements Animal @key(fields: \"id\", resolvable: false) { id: ID! }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "INTERFACE_KEY_MISSING_IMPLEMENTATION_TYPE", Message: "petstore_api 1.0.0 has a resolvable @key on Animal, but doesn't define its implementation Cat",
			}},
		},
		"an implementation without a field of its interface": {
			api:     "type Query { animals: [Animal] @shareable }\ninterface Animal { name: String }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! name: String }\n",
			reviews: "type Query { animals: [Animal] @shareable }\ninterface Animal { name: String age: Int }\ntype Cat implements Animal @key(fields: \"id\") { id: ID! name: String age: Int }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "INTERFACE_FIELD_NO_IMPLEM", Message: "Dog implements Animal in petstore_api 1.0.0, but has no field age, which Animal has in petstore_reviews 1.0.0",
			}},
		},
		"an implementation returning what doesn't fit its interface": {
			api:     "type Query { animals: [Animal!]! }\ninterface Animal @key(fields: \"id\") { id: ID! }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! tags: [String!] @shareable }\n",
			reviews: "type Animal @key(fields: \"id\") @interfaceObject { id: ID! tags: [String!]! @shareable }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "INVALID_GRAPHQL", Message: "Dog.tags returns [String!] in petstore_api 1.0.0, but Animal.tags, which it implements, returns [String!]! in petstore_reviews 1.0.0",
			}},
		},
		"an @inaccessible query root": {
			api:      "type Query @inaccessible { pet: String }\n",
			expected: []graphqlcontracts.CompositionError{{Code: "QUERY_ROOT_TYPE_INACCESSIBLE", Message: "petstore_api 1.0.0 marks its query root Query @inaccessible"}},
		},
		"an @inaccessible field implementing an interface's": {
			api: "type Query { animal: Animal }\ninterface Animal { id: ID! name: String }\ntype Dog implements Animal { id: ID! name: String @inaccessible }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "IMPLEMENTED_BY_INACCESSIBLE", Message: "petstore_api 1.0.0 marks Dog.name @inaccessible, but it implements Animal.name, which is in the graph",
			}},
		},
		"an @inaccessible argument implementing an interface's": {
			api: "type Query { animal: Animal }\ninterface Animal { name(locale: String): String }\ntype Dog implements Animal { name(locale: String @inaccessible): String }\n",
			expected: []graphqlcontracts.CompositionError{{
				Code: "IMPLEMENTED_BY_INACCESSIBLE", Message: "petstore_api 1.0.0 marks Dog.name(locale:) @inaccessible, but it implements Animal.name(locale:), which is in the graph",
			}},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			members := []*model.PersistedContract{federationRulesMember(t, "petstore_api", tc.api)}
			if tc.reviews != "" {
				members = append(members, federationRulesMember(t, "petstore_reviews", tc.reviews))
			}

			_, errors := graphqlcontracts.ToComposedGraph("petstore_graph", members)

			assert.Equal(t, tc.expected, errors)
		})
	}
}

func TestToComposedGraph_AnExternalAProvidesSelects_SharesTheFieldWithItsOwner(t *testing.T) {
	reviews := federationRulesMember(t, "petstore_reviews", "type Query { pet: Pet @provides(fields: \"name\") }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n")

	_, notShared := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		federationRulesMember(t, "petstore_api", "type Pet @key(fields: \"id\") { id: ID! name: String }\n"),
		reviews,
	})
	_, shared := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		federationRulesMember(t, "petstore_api", "type Pet @key(fields: \"id\") { id: ID! name: String @shareable }\n"),
		reviews,
	})

	assert.Equal(t, []graphqlcontracts.CompositionError{{
		Code: "INVALID_FIELD_SHARING", Message: "petstore_api 1.0.0 and petstore_reviews 1.0.0 both resolve Pet.name without @shareable",
	}}, notShared)
	assert.Empty(t, shared)
}

func TestToComposedGraph_AnImplementationRedeclaringAFieldOfAnInterfaceObject_SharesIt(t *testing.T) {
	api := func(shareable string) *model.PersistedContract {
		return federationRulesMember(t, "petstore_api", "type Query { animals: [Animal!]! }\ninterface Animal @key(fields: \"id\") { id: ID! }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! rating: Int"+shareable+" }\n")
	}
	reviews := func(shareable string) *model.PersistedContract {
		return federationRulesMember(t, "petstore_reviews", "type Animal @key(fields: \"id\") @interfaceObject { id: ID! rating: Int"+shareable+" }\n")
	}

	_, notShared := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{api(""), reviews("")})
	_, shared := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{api(" @shareable"), reviews(" @shareable")})

	assert.Equal(t, []graphqlcontracts.CompositionError{{
		Code: "INVALID_FIELD_SHARING", Message: "petstore_api 1.0.0 and petstore_reviews 1.0.0 both resolve Dog.rating without @shareable",
	}}, notShared)
	assert.Empty(t, shared)
}

func TestToComposedGraph_AGraphWithoutSubgraphs_ComposesEmpty(t *testing.T) {
	composed, errors := graphqlcontracts.ToComposedGraph("petstore_graph", nil)

	require.Empty(t, errors)
	assert.Empty(t, composed.Resources)
}
