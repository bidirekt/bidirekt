package descriptor_test

import (
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/descriptor"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

var restGrammar = restcontracts.New().Grammar()

var contractGrammar = descriptor.Contract(
	descriptor.Fields{"rest": restGrammar.Provides},
	descriptor.Fields{"rest": restGrammar.Consumes},
	descriptor.CoreVocabulary(),
)

func contractDocument(t *testing.T, source string) any {
	t.Helper()

	var document any
	require.NoError(t, yaml.Unmarshal([]byte(source), &document))

	return document
}

func TestContract_AValidContractHasNoViolation(t *testing.T) {
	source := `contract: bidirekt
provides:
  rest:
    "/todos":
      get:
        responses:
          "200": Todos
      post:
        request: CreateTodoRequest
        responses:
          "200": Todo
    "/todos/*":
      get:
        responses:
          200: Todo
      put:
        request: UpdateTodoRequest
        responses:
          200: Todo
      delete:
        responses:
          200: Message
consumes:
  billing_api:
    rest:
      "/invoices":
        get:
          responses:
            "200": Invoice
schemas:
  Todo:
    type: object
    description: a todo
    properties:
      todoId:
        type: integer
      title:
        type: string
        optional: true
      tags:
        type: array
        items:
          type: string
  Todos:
    type: array
    items:
      ref: Todo
  Invoice:
    type: object
    properties:
      total:
        type: float
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	assert.Empty(t, violations)
}

func TestContract_EachSideTakesOnlyItsOwnGrammar(t *testing.T) {
	grammar := descriptor.Contract(
		descriptor.Fields{"sided": descriptor.Object(descriptor.Fields{"graph": descriptor.String()})},
		descriptor.Fields{"sided": descriptor.Object(descriptor.Fields{"query": descriptor.String()})},
		descriptor.CoreVocabulary(),
	)
	document := map[string]any{
		"provides": map[string]any{"sided": map[string]any{"graph": "pets", "query": "pet"}},
		"consumes": map[string]any{"pets_api": map[string]any{"sided": map[string]any{"graph": "pets", "query": "pet"}}},
	}

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "key.unknown",
			Path:      "consumes;pets_api;sided;graph",
			Source:    "api.yaml",
			Details:   map[string]any{"key": "graph"},
		},
		{
			ErrorCode: "key.unknown",
			Path:      "provides;sided;query",
			Source:    "api.yaml",
			Details:   map[string]any{"key": "query"},
		},
	}, descriptor.Validate(grammar, document, "api.yaml"))
}

func TestContract_PatchWithRequestAndResponses_IsAcceptedInProvidesAndConsumes(t *testing.T) {
	source := `contract: bidirekt
provides:
  rest:
    /pets/*:
      patch:
        request: PetPatch
        responses:
          200: Pet
consumes:
  pets_api:
    rest:
      /pets/*:
        patch:
          request: PetPatch
          responses:
            200: Pet
schemas:
  PetPatch:
    type: object
    properties:
      name:
        type: string
  Pet:
    type: object
    properties:
      id:
        type: string
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	assert.Empty(t, violations)
}

func TestContract_FiveErrorsInOnePass(t *testing.T) {
	source := `contract: bidirekt
provides:
  rest:
    /pets:
      options:
        responses:
          200: Pet
    "/users/{id}":
      get:
        responses:
          200: Pet
consumes:
  billing:
    rest:
      /invoices:
        get:
          responses:
            600: Invoice
schemas:
  Pet:
    type: decimal
  Tags:
    type: array
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 5)

	for _, found := range violations {
		assert.Equal(t, "api.yaml", found.Source)
	}

	assert.Equal(t, "status.out_of_range", violations[0].ErrorCode)
	assert.Equal(t, "consumes;billing;rest;/invoices;get;responses;600", violations[0].Path)
	assert.Equal(t, "600", violations[0].Details["key"])

	assert.Equal(t, "key.unknown", violations[1].ErrorCode)
	assert.Equal(t, "provides;rest;/pets;options", violations[1].Path)
	assert.Equal(t, map[string]any{"key": "options"}, violations[1].Details)

	assert.Equal(t, "endpoint.syntax", violations[2].ErrorCode)
	assert.Equal(t, "provides;rest;/users/{id}", violations[2].Path)
	assert.Equal(t, "/users/{id}", violations[2].Details["key"])
	assert.Equal(t, "/users/*", violations[2].Details["suggestion"])

	assert.Equal(t, "schema.invalid_type", violations[3].ErrorCode)
	assert.Equal(t, "schemas;Pet;type", violations[3].Path)
	assert.Equal(t, "decimal", violations[3].Details["value"])

	assert.Equal(t, "schema.array_without_items", violations[4].ErrorCode)
	assert.Equal(t, "schemas;Tags", violations[4].Path)
}

func TestContract_MessageIsAnUnknownKey(t *testing.T) {
	violations := descriptor.Validate(contractGrammar, contractDocument(t, "contract: bidirekt\nprovides:\n  message:\n    greeting: hello\n"), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "key.unknown", violations[0].ErrorCode)
	assert.Equal(t, "provides;message", violations[0].Path)
}

func TestContract_EmptySchemaIsAnInvalidType(t *testing.T) {
	violations := descriptor.Validate(contractGrammar, contractDocument(t, "contract: bidirekt\nschemas:\n  Pet: {}\n"), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.invalid_type", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet", violations[0].Path)
	assert.Equal(t, "", violations[0].Details["value"])
	assert.Equal(t, "object, array, map, string, integer, float, number, boolean, enum, union, any", violations[0].Details["allowed"])
}

func TestContract_NullSchemaIsAnInvalidType(t *testing.T) {
	violations := descriptor.Validate(contractGrammar, contractDocument(t, "contract: bidirekt\nschemas:\n  Pet:\n"), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.invalid_type", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet", violations[0].Path)
}

func TestContract_NonBooleanOptionalIsAnInvalidKind(t *testing.T) {
	source := "contract: bidirekt\nschemas:\n  Pet:\n    type: object\n    properties:\n      id:\n        type: string\n        optional: maybe\n"

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "value.invalid_kind", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet;properties;id;optional", violations[0].Path)
	assert.Equal(t, map[string]any{"expected": "boolean", "got": "string"}, violations[0].Details)
}

func TestContract_OptionalOnANamedSchemaIsNotAllowed(t *testing.T) {
	for _, optional := range []string{"true", "false"} {
		t.Run(optional, func(t *testing.T) {
			source := "contract: bidirekt\nschemas:\n  Pet:\n    type: object\n    optional: " + optional + "\n    properties:\n      id:\n        type: string\n"

			violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "schema.optional_not_allowed", violations[0].ErrorCode)
			assert.Equal(t, "schemas;Pet", violations[0].Path)
			assert.Equal(t, "api.yaml", violations[0].Source)
			assert.Equal(t, map[string]any{"position": "schema"}, violations[0].Details)
		})
	}
}

func TestContract_NullOptionalOrNullableOnANamedSchemaIsValid(t *testing.T) {
	for name, flag := range map[string]string{
		"null optional": "optional: ~",
		"nullable":      "nullable: true",
	} {
		t.Run(name, func(t *testing.T) {
			source := "contract: bidirekt\nschemas:\n  Pet:\n    type: object\n    " + flag + "\n    properties:\n      id:\n        type: string\n"

			violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

			assert.Empty(t, violations)
		})
	}
}

func TestContract_NullDocumentDoesNotViolate(t *testing.T) {
	violations := descriptor.Validate(contractGrammar, nil, "api.yaml")

	assert.Empty(t, violations)
}

func TestContract_RootThatIsNotAMappingIsAnInvalidKind(t *testing.T) {
	violations := descriptor.Validate(contractGrammar, contractDocument(t, "- a\n- b\n"), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "value.invalid_kind", violations[0].ErrorCode)
	assert.Equal(t, "", violations[0].Path)
	assert.Equal(t, map[string]any{"expected": "mapping", "got": "sequence"}, violations[0].Details)
}

func TestContract_DecodedJSONFollowsTheSamePath(t *testing.T) {
	source := `{"contract": "bidirekt","provides": {"rest": {"/pets": {"get": {"responses": {"200": "Pet", "600": "Nope"}}}}}}`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "status.out_of_range", violations[0].ErrorCode)
	assert.Equal(t, "provides;rest;/pets;get;responses;600", violations[0].Path)
	assert.Equal(t, "api.yaml", violations[0].Source)
}

func TestContract_EndpointWithAParameterIsRejectedInProvidesAndConsumes(t *testing.T) {
	source := `contract: bidirekt
provides:
  rest:
    "/users/{userId}":
      get:
        responses:
          200: User
consumes:
  users_api:
    rest:
      "/users/{userId}":
        get:
          responses:
            200: User
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 2)

	assert.Equal(t, "endpoint.syntax", violations[0].ErrorCode)
	assert.Equal(t, "consumes;users_api;rest;/users/{userId}", violations[0].Path)
	assert.Equal(t, "/users/{userId}", violations[0].Details["key"])
	assert.Equal(t, "/users/*", violations[0].Details["suggestion"])

	assert.Equal(t, "endpoint.syntax", violations[1].ErrorCode)
	assert.Equal(t, "provides;rest;/users/{userId}", violations[1].Path)
	assert.Equal(t, "/users/{userId}", violations[1].Details["key"])
	assert.Equal(t, "/users/*", violations[1].Details["suggestion"])
}

func TestContract_InvalidServiceNameStopsTheDescent(t *testing.T) {
	source := `contract: bidirekt
consumes:
  "Bad;Svc":
    rest:
      "/users/{id}":
        patch:
          responses:
            600: Missing
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "service.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "consumes;Bad;Svc", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "Bad;Svc", "error": "must be lowercase letters and digits, words joined by _ or -"}, violations[0].Details)
}

func TestContract_PropertyNameWithASemicolonIsRejected(t *testing.T) {
	for name, path := range map[string]string{
		"x;y": "schemas;Pet;properties;x;y",
		";y":  "schemas;Pet;properties;;y",
	} {
		t.Run(name, func(t *testing.T) {
			source := "contract: bidirekt\nschemas:\n  Pet:\n    type: object\n    properties:\n      \"" + name + "\":\n        type: string\n"

			violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "property.name_syntax", violations[0].ErrorCode)
			assert.Equal(t, path, violations[0].Path)
			assert.Equal(t, "api.yaml", violations[0].Source)
			assert.Equal(t, map[string]any{"key": name, "error": `must not contain ";" or control characters`}, violations[0].Details)
		})
	}
}

func TestContract_PropertyAndSchemaNamesWithReservedPathCharactersAreAccepted(t *testing.T) {
	source := "contract: bidirekt\nschemas:\n" +
		"  com.acme.Card:\n    type: object\n    properties:\n" +
		"      user.name: { type: string }\n" +
		"      tags[]: { type: string }\n" +
		"      \"a{b}\": { type: string }\n" +
		"      card(x): { type: string }\n"

	assert.Empty(t, descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml"))
}

func TestContract_EmptyPropertyNameIsRejected(t *testing.T) {
	source := "contract: bidirekt\nschemas:\n  Pet:\n    type: object\n    properties:\n      \"\":\n        type: string\n"

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "property.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet;properties;", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "", "error": "must not be empty"}, violations[0].Details)
}

func TestContract_PropertyNameWithAControlCharacterIsRejected(t *testing.T) {
	source := `contract: bidirekt
schemas:
  Pet:
    type: object
    properties:
      "a\x00b":
        type: string
      "a\tb":
        type: string
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 2)
	assert.Equal(t, "property.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet;properties;a\x00b", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "a\x00b", "error": `must not contain ";" or control characters`}, violations[0].Details)
	assert.Equal(t, "property.name_syntax", violations[1].ErrorCode)
	assert.Equal(t, "schemas;Pet;properties;a\tb", violations[1].Path)
	assert.Equal(t, map[string]any{"key": "a\tb", "error": `must not contain ";" or control characters`}, violations[1].Details)
}

func TestContract_RejectedPropertyIsReportedOnlyByItsName(t *testing.T) {
	source := "contract: bidirekt\nschemas:\n  Pet:\n    type: object\n    properties:\n      user;name:\n        type: decimal\n"

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "property.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet;properties;user;name", violations[0].Path)
}

func TestContract_SchemaNameWithASemicolonIsRejected(t *testing.T) {
	source := "contract: bidirekt\nschemas:\n  Pet;v2:\n    type: object\n    properties:\n      id:\n        type: string\n"

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet;v2", violations[0].Path)
	assert.Equal(t, "api.yaml", violations[0].Source)
	assert.Equal(t, map[string]any{"key": "Pet;v2", "error": `must not contain ";" or control characters`}, violations[0].Details)
}

func TestContract_EmptySchemaNameIsRejected(t *testing.T) {
	source := "contract: bidirekt\nschemas:\n  \"\":\n    type: object\n    properties:\n      id:\n        type: string\n"

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "schemas;", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "", "error": "must not be empty"}, violations[0].Details)
}

func TestContract_SchemaNameWithAControlCharacterIsRejected(t *testing.T) {
	source := `contract: bidirekt
schemas:
  "Pet\x00":
    type: object
    properties:
      id:
        type: string
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet\x00", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "Pet\x00", "error": `must not contain ";" or control characters`}, violations[0].Details)
}

func TestContract_RejectedSchemaIsReportedOnlyByItsName(t *testing.T) {
	source := `contract: bidirekt
provides:
  rest:
    /pets:
      post:
        request: Pet;v2
schemas:
  Pet;v2:
    type: decimal
`

	violations := descriptor.Validate(contractGrammar, contractDocument(t, source), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "schemas;Pet;v2", violations[0].Path)
}
