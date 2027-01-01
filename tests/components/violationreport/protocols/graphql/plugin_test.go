package graphql_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	graphqlviolationreport "github.com/bidirekt/bidirekt/internal/components/violationreport/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

func TestToSentence_WritesEveryGraphQLCode(t *testing.T) {
	reporter := violationreport.NewReporter([]violationreport.ProtocolSentences{graphqlviolationreport.New()})

	for _, test := range []struct {
		refused  violation.Violation
		sentence string
	}{
		{
			violation.Violation{ErrorCode: "graph.without_schema", Path: "provides;graphql;graph", Source: "contracts/api.yaml", Details: map[string]any{"graph": "petstore_graph"}},
			`graph «"petstore_graph"» without a GraphQL schema at provides graphql, pass its .graphql, .graphqls or .gql in the same command`,
		},
		{
			violation.Violation{ErrorCode: "schema.scalar_not_allowed", Path: "schemas;Pet;properties;bornAt;type", Source: "contracts/web.yaml", Details: map[string]any{"protocol": "rest"}},
			`type «"scalar"» is only allowed in GraphQL contracts at schemas Pet properties bornAt`,
		},
		{
			violation.Violation{ErrorCode: "schema.arguments_not_allowed", Path: "schemas;Pet;properties;reviews;arguments", Source: "contracts/web.yaml", Details: map[string]any{"protocol": "rest"}},
			`«"arguments"» is only allowed in GraphQL contracts at schemas Pet properties reviews`,
		},
		{
			violation.Violation{ErrorCode: "schema.arguments_not_object", Path: "consumes;petstore_api;graphql;query;pet;arguments", Source: "petstore_web.yaml", Details: map[string]any{"reason": "not_object", "schema": "PetId", "type": "string"}},
			`«"arguments"» must name an object schema at consumes petstore_api graphql query pet: PetId is string`,
		},
		{
			violation.Violation{ErrorCode: "schema.arguments_not_object", Path: "consumes;petstore_api;graphql;query;pet;arguments", Source: "petstore_web.yaml", Details: map[string]any{"reason": "nullable", "schema": "MaybeArgs"}},
			`«"arguments"» must name a non-nullable schema at consumes petstore_api graphql query pet: MaybeArgs is nullable`,
		},
		{
			violation.Violation{ErrorCode: "schema.arguments_not_object", Path: "schemas;MaybePet;properties;reviews;arguments", Source: "petstore_web.yaml", Details: map[string]any{"reason": "not_object", "schema": "First", "type": "integer"}},
			`«"arguments"» must name an object schema at schemas MaybePet properties reviews: First is integer`,
		},
		{
			violation.Violation{ErrorCode: "schema.arguments_not_object", Path: "schemas;MaybePet;properties;reviews;arguments", Source: "petstore_web.yaml", Details: map[string]any{"reason": "nullable", "schema": "ReviewsArgs"}},
			`«"arguments"» must name a non-nullable schema at schemas MaybePet properties reviews: ReviewsArgs is nullable`,
		},
		{
			violation.Violation{ErrorCode: "schema.arguments_not_object", Path: "consumes;petstore_api;graphql;query;pet;arguments", Source: "petstore_web.yaml", Details: map[string]any{"name": "PetInput", "reason": "named", "schema": "PetArgs"}},
			`«"arguments"» must name a schema without «"name"» at consumes petstore_api graphql query pet: PetArgs names the GraphQL type PetInput, a field's arguments are not a GraphQL type: remove its «"name"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.arguments_not_object", Path: "consumes;petstore_api;graphql;query;pet;arguments", Source: "petstore_web.yaml", Details: map[string]any{"reason": "something_new", "schema": "PetId"}},
			`schema.arguments_not_object at consumes petstore_api graphql query pet arguments (reason: something_new, schema: PetId)`,
		},
		{
			violation.Violation{ErrorCode: "schema.typename_not_allowed", Path: "schemas;Pet;properties;__typename", Source: "contracts/web.yaml", Details: map[string]any{"protocol": "rest"}},
			`«"__typename"» is only allowed in GraphQL contracts at schemas Pet`,
		},
		{
			violation.Violation{ErrorCode: "schema.typename_not_string_or_enum", Path: "schemas;Pet;properties;__typename", Source: "contracts/web.yaml", Details: map[string]any{"type": "object"}},
			`«"__typename"» must be an enum or a string schema at schemas Pet: it is object, list the type names it reads in an enum's «"members"», or read any type name as a string`,
		},
		{
			violation.Violation{ErrorCode: "schema.scalar_without_name", Path: "schemas;Pet;properties;bornAt", Source: "contracts/web.yaml"},
			`scalar schema without name at schemas Pet properties bornAt`,
		},
		{
			violation.Violation{ErrorCode: "returns.required", Path: "consumes;petstore_api;graphql;query;pet", Source: "contracts/web.yaml"},
			`missing «"returns"» at consumes petstore_api graphql query pet`,
		},
		{
			violation.Violation{ErrorCode: "graph.name_taken", Path: "provides;graphql;graph", Source: "contracts/api.yaml", Details: map[string]any{"graph": "petstore_graph"}},
			`graph name «"petstore_graph"» is already a participant name at provides graphql, pick another graph name`,
		},
		{
			violation.Violation{ErrorCode: "graph.name_syntax", Path: "provides;graphql;graph", Source: "contracts/api.yaml", Details: map[string]any{"error": "must be snake_case", "graph": "Petstore-Graph"}},
			`invalid graph name «"Petstore-Graph"» at provides graphql, must be snake_case`,
		},
		{
			violation.Violation{ErrorCode: "graph.conflict", Path: "provides;graphql;graph", Source: "contracts/orders.yaml", Details: map[string]any{"declared": "petstore_graph", "declaredIn": "contracts/api.yaml", "graph": "other_graph"}},
			`graph «"other_graph"» conflicts with graph «"petstore_graph"» declared in contracts/api.yaml at provides graphql, a contract belongs to one graph: declare the same name in every file`,
		},
		{
			violation.Violation{ErrorCode: "operation.name_syntax", Path: "consumes;petstore_api;graphql;query;pets(first: 10)", Source: "contracts/web.yaml", Details: map[string]any{"name": "pets(first: 10)"}},
			`invalid GraphQL field name «"pets(first: 10)"» at consumes petstore_api graphql query, write the field name only; arguments go in «"arguments"»`,
		},
		{
			violation.Violation{ErrorCode: "member.inline_not_allowed", Path: "schemas;Pet;properties;id;members;string", Source: "contracts/web.yaml", Details: map[string]any{"member": "string"}},
			`GraphQL has no unions of scalars: member «"string"» needs a ref at schemas Pet properties id`,
		},
		{
			violation.Violation{ErrorCode: "schema.any_not_allowed", Path: "schemas;Pet;properties;metadata;type", Source: "contracts/web.yaml"},
			`«"type: any"» is not allowed in a schema GraphQL reaches at schemas Pet properties metadata`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet;properties;bornAt", Source: "contracts/web.yaml", Details: map[string]any{"key": "name", "type": "string"}},
			`«"name"» is not allowed on a string schema at schemas Pet properties bornAt, use it with «"type: scalar"», «"type: object"» or «"type: enum"» (GraphQL contracts only)`,
		},
	} {
		t.Run(test.refused.ErrorCode, func(t *testing.T) {
			assert.Equal(t, test.sentence, marked(t, reporter.ToSentence(test.refused)))
		})
	}
}

func TestToSentence_LeavesTheCodesOfOtherProtocolsToThem(t *testing.T) {
	_, known := graphqlviolationreport.New().ToSentence(violation.Violation{ErrorCode: "endpoint.syntax"})

	assert.False(t, known)
}

// marked writes a code segment between « and »; the rest of the sentence is plain.
func marked(t *testing.T, sentence breakreport.Phrase) string {
	t.Helper()

	var text strings.Builder
	for _, segment := range sentence {
		require.False(t, segment.IsName())

		if segment.IsCode() {
			text.WriteString("«" + segment.Text + "»")
		} else {
			text.WriteString(segment.Text)
		}
	}

	return text.String()
}
