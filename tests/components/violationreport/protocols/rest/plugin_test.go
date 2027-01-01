package rest_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	restviolationreport "github.com/bidirekt/bidirekt/internal/components/violationreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

func TestToSentence_WritesEveryRESTCode(t *testing.T) {
	reporter := violationreport.NewReporter([]violationreport.ProtocolSentences{restviolationreport.New()})

	for _, test := range []struct {
		refused  violation.Violation
		sentence string
	}{
		{
			violation.Violation{ErrorCode: "endpoint.syntax", Path: "provides;rest;/users/{userId}", Source: "api.yaml", Details: map[string]any{"error": "dynamic path segments must use *", "key": "/users/{userId}"}},
			`invalid endpoint «"/users/{userId}"» in provides, dynamic path segments must use *`,
		},
		{
			violation.Violation{ErrorCode: "status.out_of_range", Path: "provides;rest;/pets;get;responses;999", Source: "api.yaml", Details: map[string]any{"error": "must be between 100 and 599", "key": "999"}},
			`invalid status code «"999"» at provides rest /pets get responses, must be between 100 and 599`,
		},
		{
			violation.Violation{ErrorCode: "openapi.ref_unresolved", Path: "paths;/pets;get;responses;200;content;application/json;schema", Source: "openapi.json", Details: map[string]any{"ref": "#/components/schemas/Pets"}},
			`«"$ref: #/components/schemas/Pets"» points to nothing at paths /pets get responses 200 content application/json schema`,
		},
		{
			violation.Violation{ErrorCode: "endpoint.syntax", Path: "provides;rest;/adoptions/{petId}", Source: "contracts/generated.yaml", Details: map[string]any{"error": "dynamic path segments must use *", "key": "/adoptions/{petId}", "suggestion": "/adoptions/*"}},
			`invalid endpoint «"/adoptions/{petId}"» in provides, write «"/adoptions/*"» (dynamic path segments must use *)`,
		},
		{
			violation.Violation{ErrorCode: "endpoint.syntax", Path: "provides;rest;/pets/p*", Source: "api.yaml", Details: map[string]any{"error": "dynamic path segments must use *", "key": "/pets/p*"}},
			`invalid endpoint «"/pets/p*"» in provides, dynamic path segments must use *`,
		},
		{
			violation.Violation{ErrorCode: "endpoint.syntax", Path: "consumes;petstore;rest;/adoptions/{petId}", Source: "api.yaml", Details: map[string]any{"error": "dynamic path segments must use *", "key": "/adoptions/{petId}", "suggestion": "/adoptions/*"}},
			`invalid endpoint «"/adoptions/{petId}"» in consumes petstore, write «"/adoptions/*"» (dynamic path segments must use *)`,
		},
		{
			violation.Violation{ErrorCode: "endpoint.syntax", Path: "provides;graphql;/pets/{petId}", Source: "api.yaml", Details: map[string]any{"error": "dynamic path segments must use *", "key": "/pets/{petId}"}},
			`invalid endpoint «"/pets/{petId}"» at provides graphql, dynamic path segments must use *`,
		},
		{
			violation.Violation{ErrorCode: "openapi.swagger_unsupported", Path: "swagger", Source: "openapi.yaml", Details: map[string]any{"version": "2.0"}},
			`Swagger 2.0 is not supported: convert it to OpenAPI 3.x`,
		},
		{
			violation.Violation{ErrorCode: "openapi.version_unsupported", Path: "openapi", Source: "openapi.yaml", Details: map[string]any{"version": "4.0"}},
			`OpenAPI 4.0 is not supported: use 3.0, 3.1 or 3.2`,
		},
		{
			violation.Violation{ErrorCode: "openapi.document_duplicate", Source: "contracts/v2.json", Details: map[string]any{"declaredIn": "contracts/v1.json"}},
			`a second OpenAPI document, the first is contracts/v1.json: send one per publish`,
		},
		{
			violation.Violation{ErrorCode: "openapi.ref_external", Path: "paths;/pets;get;responses;200;content;application/json;schema", Source: "openapi.yaml", Details: map[string]any{"ref": "./schemas/pet.yaml"}},
			`«"$ref: ./schemas/pet.yaml"» points outside the document at paths /pets get responses 200 content application/json schema: bundle it first (redocly bundle)`,
		},
		{
			violation.Violation{ErrorCode: "openapi.ref_unresolved", Path: "components;schemas;Pet;properties;owner", Source: "openapi.yaml", Details: map[string]any{"ref": "#/components/schemas/Owner"}},
			`«"$ref: #/components/schemas/Owner"» points to nothing at components schemas Pet properties owner`,
		},
		{
			violation.Violation{ErrorCode: "openapi.endpoint_segment", Path: "paths;/pets/{name}.json", Source: "openapi.yaml", Details: map[string]any{"endpoint": "/pets/{name}.json", "segment": "{name}.json"}},
			`path «"/pets/{name}.json"» has segment «"{name}.json"», which is neither text nor a whole {parameter}`,
		},
		{
			violation.Violation{ErrorCode: "openapi.allof_conflict", Path: "components;schemas;Dog", Source: "openapi.yaml", Details: map[string]any{"property": "id", "types": []string{"string", "integer"}}},
			`allOf declares «"id"» as string and integer at components schemas Dog`,
		},
		{
			violation.Violation{ErrorCode: "openapi.allof_conflict", Path: "components;schemas;Dog", Source: "openapi.yaml", Details: map[string]any{"property": "", "types": []string{"string", "integer"}}},
			`allOf declares string and integer at components schemas Dog`,
		},
		{
			violation.Violation{ErrorCode: "openapi.allof_conflict", Path: "components;schemas;Dog", Source: "openapi.yaml", Details: map[string]any{"property": `owner.["a.b"]`, "types": []string{"string", "integer"}}},
			`allOf declares «"owner.["a.b"]"» as string and integer at components schemas Dog`,
		},
		{
			violation.Violation{ErrorCode: "openapi.allof_too_complex", Path: "components;schemas;A1;properties;q;allOf", Source: "openapi.yaml"},
			`allOf intersections grow without bound at components schemas A1 properties q allOf: simplify the recursive allOf`,
		},
		{
			violation.Violation{ErrorCode: "openapi.provides_rest_conflict", Path: "provides;rest", Source: "contracts/api.yaml", Details: map[string]any{"openapi": "contracts/openapi.json"}},
			`provides.rest conflicts with the OpenAPI contracts/openapi.json, which is this provider's REST contract`,
		},
	} {
		t.Run(test.refused.ErrorCode, func(t *testing.T) {
			assert.Equal(t, test.sentence, marked(t, reporter.ToSentence(test.refused)))
		})
	}
}

func TestToSentence_LeavesTheCodesOfOtherProtocolsToThem(t *testing.T) {
	_, known := restviolationreport.New().ToSentence(violation.Violation{ErrorCode: "returns.required"})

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
