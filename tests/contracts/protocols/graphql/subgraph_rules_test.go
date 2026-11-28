package graphql_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/broker/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/broker/internal/contracts/protocols/graphql"
	"github.com/bidirekt/broker/internal/contracts/violation"
	"github.com/bidirekt/broker/internal/model"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
)

const subgraphRulesLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@external", "@override", "@inaccessible", "@interfaceObject", "@provides", "@requires", "@tag"])
`

func subgraphRulesViolations(t *testing.T, sdl string) []violation.Violation {
	t.Helper()

	graph := protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
		"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
	}}

	declarations, err := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: "api.graphqls", Content: subgraphRulesLink + sdl}}, graph)
	require.NoError(t, err)

	return declarations.Violations
}

func TestSDLFormat_EachSubgraphRule_IsAViolationAtTheElementThatBreaksIt(t *testing.T) {
	cases := map[string]struct {
		sdl       string
		expected  violation.Violation
		alongside []violation.Violation
	}{
		"a @key whose fields is no string": {
			sdl:      "type Query { pet: Pet }\ntype Pet @key(fields: id) { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.key_invalid_fields_type", Path: "Pet", Details: map[string]any{"directive": "key", "fields": "id"}},
		},
		"a @key selecting a field with arguments": {
			sdl:      "type Query { pet: Pet }\ntype Pet @key(fields: \"tag\") { tag(locale: String): String! }\n",
			expected: violation.Violation{ErrorCode: "federation.key_fields_has_args", Path: "Pet", Details: map[string]any{"directive": "key", "fields": "tag", "field": "Pet.tag"}},
		},
		"a @key selecting an interface": {
			sdl:      "type Query { pet: Pet }\ntype Pet @key(fields: \"owner { id }\") { owner: Owner! }\ninterface Owner { id: ID! }\ntype Shop implements Owner { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.key_fields_select_invalid_type", Path: "Pet", Details: map[string]any{"directive": "key", "fields": "owner { id }", "field": "Pet.owner"}},
		},
		"a @key with a directive": {
			sdl:      "type Query { pet: Pet }\ntype Pet @key(fields: \"id @skip(if: true)\") { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.key_directive_in_fields_arg", Path: "Pet", Details: map[string]any{"directive": "key", "fields": "id @skip(if: true)", "field": "Pet.id"}},
		},
		"a @key selecting an object field without its fields": {
			sdl:      "type Query { pet: Pet }\ntype Pet @key(fields: \"owner\") { owner: Owner! }\ntype Owner { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.key_invalid_fields", Path: "Pet", Details: map[string]any{"directive": "key", "fields": "owner", "field": "Pet.owner"}},
		},
		"a @provides selecting a field the type lacks": {
			sdl:      "type Query { pet: Pet @provides(fields: \"title\") }\ntype Pet @key(fields: \"id\") { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.provides_invalid_fields", Path: "Query.pet", Details: map[string]any{"directive": "provides", "fields": "title", "field": "Pet.title"}},
		},
		"a @provides whose fields is no string": {
			sdl:       "type Query { pet: Pet @provides(fields: name) }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n",
			expected:  violation.Violation{ErrorCode: "federation.provides_invalid_fields_type", Path: "Query.pet", Details: map[string]any{"directive": "provides", "fields": "name"}},
			alongside: []violation.Violation{{ErrorCode: "federation.external_unused", Path: "Pet.name", Source: "api.graphqls", Details: map[string]any{}}},
		},
		"a @provides selecting a field with arguments": {
			sdl:      "type Query { pet: Pet @provides(fields: \"name\") }\ntype Pet @key(fields: \"id\") { id: ID! name(locale: String): String @external }\n",
			expected: violation.Violation{ErrorCode: "federation.provides_fields_has_args", Path: "Query.pet", Details: map[string]any{"directive": "provides", "fields": "name", "field": "Pet.name"}},
		},
		"a @provides with a directive": {
			sdl:      "type Query { pet: Pet @provides(fields: \"name @skip(if: true)\") }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n",
			expected: violation.Violation{ErrorCode: "federation.provides_directive_in_fields_arg", Path: "Query.pet", Details: map[string]any{"directive": "provides", "fields": "name @skip(if: true)", "field": "Pet.name"}},
		},
		"a @provides selecting a field the subgraph resolves": {
			sdl:      "type Query { pet: Pet @provides(fields: \"name\") }\ntype Pet @key(fields: \"id\") { id: ID! name: String }\n",
			expected: violation.Violation{ErrorCode: "federation.provides_fields_missing_external", Path: "Query.pet", Details: map[string]any{"directive": "provides", "fields": "name", "field": "Pet.name"}},
		},
		"a @provides on a field returning no object": {
			sdl:      "type Query { petName: String @provides(fields: \"name\") }\n",
			expected: violation.Violation{ErrorCode: "federation.provides_on_non_object_field", Path: "Query.petName", Details: map[string]any{"type": "String"}},
		},
		"a @provides on an interface's field": {
			sdl:      "type Query { animal: Animal }\ninterface Animal { pet: Pet @provides(fields: \"name\") }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! pet: Pet }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n",
			expected: violation.Violation{ErrorCode: "federation.provides_unsupported_on_interface", Path: "Animal.pet", Details: map[string]any{"interface": "Animal"}},
		},
		"a @provides on an @external field": {
			sdl:       "type Query { pet: Pet @shareable @external @provides(fields: \"name\") }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n",
			expected:  violation.Violation{ErrorCode: "federation.external_collision_with_another_directive", Path: "Query.pet", Details: map[string]any{"directive": "provides"}},
			alongside: []violation.Violation{{ErrorCode: "federation.external_unused", Path: "Query.pet", Source: "api.graphqls", Details: map[string]any{}}},
		},
		"an @external no directive uses": {
			sdl:      "type Query { pet: Pet }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external }\n",
			expected: violation.Violation{ErrorCode: "federation.external_unused", Path: "Pet.name", Details: map[string]any{}},
		},
		"a merged directive on an @external field": {
			sdl:      "type Query { pet: Pet @provides(fields: \"name\") }\ntype Pet @key(fields: \"id\") { id: ID! name: String @external @deprecated }\n",
			expected: violation.Violation{ErrorCode: "federation.merged_directive_application_on_external", Path: "Pet.name", Details: map[string]any{"directive": "@deprecated"}},
		},
		"an interface's @key an implementation can't resolve": {
			sdl:      "type Query { animal: Animal }\ninterface Animal @key(fields: \"id\") { id: ID! }\ntype Dog implements Animal @key(fields: \"id\", resolvable: false) { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.interface_key_not_on_implementation", Path: "Animal", Details: map[string]any{"fields": "id", "unresolvable": "Dog"}},
		},
		"an @interfaceObject without a @key": {
			sdl:      "type Query { animal: Animal }\ntype Animal @interfaceObject { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.interface_object_usage_error", Path: "Animal", Details: map[string]any{}},
		},
		"a @shareable on an interface's field": {
			sdl:      "type Query { animal: Animal }\ninterface Animal { id: ID! @shareable }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! }\n",
			expected: violation.Violation{ErrorCode: "federation.invalid_shareable_usage", Path: "Animal.id", Details: map[string]any{"reason": "interface_field"}},
		},
		"a @shareable twice on a field": {
			sdl:      "type Query { pets: [String!]! @shareable @shareable }\n",
			expected: violation.Violation{ErrorCode: "federation.invalid_shareable_usage", Path: "Query.pets", Details: map[string]any{"reason": "repeated"}},
		},
		"a @shareable twice on a type declaration": {
			sdl:      "type Query { pet: Pet }\ntype Pet @shareable @shareable { name: String }\n",
			expected: violation.Violation{ErrorCode: "federation.invalid_shareable_usage", Path: "Pet", Details: map[string]any{"reason": "repeated"}},
		},
		"an @override on an interface's field": {
			sdl:      "type Query { animal: Animal }\ninterface Animal { name: String @override(from: \"petstore_legacy\") }\ntype Dog implements Animal @key(fields: \"id\") { id: ID! name: String }\n",
			expected: violation.Violation{ErrorCode: "federation.override_on_interface", Path: "Animal.name", Details: map[string]any{}},
		},
		"an @override on an @interfaceObject's field": {
			sdl:      "type Query { animal: Animal }\ntype Animal @key(fields: \"id\") @interfaceObject { id: ID! name: String @override(from: \"petstore_legacy\") }\n",
			expected: violation.Violation{ErrorCode: "federation.override_collision_with_another_directive", Path: "Animal.name", Details: map[string]any{"directive": "interfaceObject"}},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tc.expected.Source = "api.graphqls"

			assert.Equal(t, append([]violation.Violation{tc.expected}, tc.alongside...), subgraphRulesViolations(t, tc.sdl))
		})
	}
}

func TestSDLFormat_AnExternalAKeyAProvidesARequiresOrAnInterfaceUses_IsNoViolation(t *testing.T) {
	sdl := `type Query {
  pet: Pet @provides(fields: "name")
  animal: Animal
}

type Pet @key(fields: "id owner { id }") {
  id: ID!
  owner: Owner! @external
  name: String @external
  weight: Int @external
  label: String @requires(fields: "weight")
}

type Owner {
  id: ID! @external
}

interface Animal {
  id: ID!
}

type Dog implements Animal @key(fields: "tag") {
  tag: String!
  id: ID! @external
}
`

	assert.Empty(t, subgraphRulesViolations(t, sdl))
}

func TestSDLFormat_AKeySelectingTypename_IsNoViolation(t *testing.T) {
	assert.Empty(t, subgraphRulesViolations(t, "type Query { pet: Pet }\ntype Pet @key(fields: \"id __typename\") { id: ID! }\n"))
}

func TestSDLFormat_AFederation1TypeWithOnlyUnusedExternals_IsRefusedWhereAFieldReturnsIt(t *testing.T) {
	graph := protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
		"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
	}}
	sdl := "type Query { review: Review }\ntype Review @key(fields: \"id\") { id: ID! author: User }\ntype User { name: String @external }\n"

	declarations, err := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: "reviews.graphqls", Content: sdl}}, graph)

	require.NoError(t, err)
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "federation.type_with_only_unused_external",
		Path:      "User",
		Source:    "reviews.graphqls",
		Details:   map[string]any{},
	}}, declarations.Violations)
}
