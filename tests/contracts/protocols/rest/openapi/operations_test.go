package openapi_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/protocols/rest/openapi"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

// declaredBody is a resource as a line: its path, what it is and the schema its body reads ("~" without one).
type declaredBody struct {
	path   string
	body   string
	schema string
}

func operationDeclarations(t *testing.T, content string) protocol.Declarations {
	t.Helper()

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: content}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	return declarations
}

func declaredBodies(t *testing.T, content string) []declaredBody {
	t.Helper()

	var bodies []declaredBody

	for _, declaration := range operationDeclarations(t, content).Resources {
		resource := declaration.Resource
		assert.Equal(t, model.Provides, resource.Direction)
		assert.Equal(t, restmodel.Protocol, resource.Protocol)
		assert.Equal(t, "openapi.yaml", declaration.Source)

		schema := "~"
		if !declaration.WithoutSchema() {
			schema = declaration.Namespace() + ":" + declaration.SchemaName()
		}

		bodies = append(bodies, declaredBody{path: declaration.Path.String(), body: resource.Identity.Describe(), schema: schema})
	}

	return bodies
}

func operationSchema(t *testing.T, content, namespace, name string) contract.Schema {
	t.Helper()

	for _, declaration := range operationDeclarations(t, content).Schemas {
		if declaration.Namespace == namespace && declaration.Name == name {
			return declaration.Schema
		}
	}

	t.Fatalf("no schema %s:%s", namespace, name)

	return contract.Schema{}
}

func TestOperations_TheEndpointIsThePathsKey_WithoutServers_AndWholeParametersAsStars(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.1.0
servers: [{url: 'https://api.example.com/v1'}]
paths:
  /pets/{petId}/photos/{photo-id}/:
    get:
      responses:
        "204": {description: none}
  /pets:
    get:
      responses:
        "204": {description: none}
`)

	assert.Equal(t, []declaredBody{
		{path: "paths;/pets;get;responses;204", body: "GET /pets 204", schema: "~"},
		{path: "paths;/pets/{petId}/photos/{photo-id}/;get;responses;204", body: "GET /pets/*/photos/* 204", schema: "~"},
	}, bodies)
}

func TestOperations_ASegmentMixingAParameterOrHoldingAnotherCharacter_IsRefused(t *testing.T) {
	_, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: `openapi: 3.1.0
paths:
  /files/{name}.json:
    get: {responses: {"204": {}}}
  /pets:batch:
    post: {responses: {"204": {}}}
  /owners/:id/pets:
    get: {responses: {"204": {}}}
  /toys/*:
    get: {responses: {"204": {}}}
  /pets:
    get: {responses: {"204": {}}}
`}}, protocol.Declarations{})

	require.NoError(t, err)
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "openapi.endpoint_segment", Path: "paths;/files/{name}.json", Source: "openapi.yaml", Details: map[string]any{"endpoint": "/files/{name}.json", "segment": "{name}.json"}},
		{ErrorCode: "openapi.endpoint_segment", Path: "paths;/owners/:id/pets", Source: "openapi.yaml", Details: map[string]any{"endpoint": "/owners/:id/pets", "segment": ":id"}},
		{ErrorCode: "openapi.endpoint_segment", Path: "paths;/pets:batch", Source: "openapi.yaml", Details: map[string]any{"endpoint": "/pets:batch", "segment": "pets:batch"}},
		{ErrorCode: "openapi.endpoint_segment", Path: "paths;/toys/*", Source: "openapi.yaml", Details: map[string]any{"endpoint": "/toys/*", "segment": "*"}},
	}, violations)
}

func TestOperations_TheRESTMethodsAreCarried_HeadOptionsAndTraceAreNot(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.2.0
paths:
  /pets:
    get: {responses: {"204": {}}}
    put: {responses: {"204": {}}}
    post: {responses: {"204": {}}}
    patch: {responses: {"204": {}}}
    delete: {responses: {"204": {}}}
    query: {responses: {"204": {}}}
    head: {responses: {"204": {}}}
    options: {responses: {"204": {}}}
    trace: {responses: {"204": {}}}
    additionalOperations:
      LINK: {responses: {"204": {}}}
`)

	var described []string
	for _, body := range bodies {
		described = append(described, body.body)
	}

	assert.Equal(t, []string{"GET /pets 204", "POST /pets 204", "PUT /pets 204", "PATCH /pets 204", "DELETE /pets 204", "QUERY /pets 204"}, described)
}

func TestOperations_OnlyNumericStatuses_AreCarried(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.0.3
paths:
  /pets:
    get:
      responses:
        200: {description: ok}
        "404": {description: missing}
        default: {description: error}
        2XX: {description: fine}
        "600": {description: beyond}
        x-note: just a note
`)

	assert.Equal(t, []declaredBody{
		{path: "paths;/pets;get;responses;200", body: "GET /pets 200", schema: "~"},
		{path: "paths;/pets;get;responses;404", body: "GET /pets 404", schema: "~"},
	}, bodies)
}

func TestOperations_ExtensionKeysInPaths_AreSkipped(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.1.0
paths:
  x-internal: true
  x-group: {get: {responses: {"204": {}}}}
  /pets:
    get: {responses: {"204": {}}, x-rate-limit: 3}
`)

	assert.Equal(t, []declaredBody{{path: "paths;/pets;get;responses;204", body: "GET /pets 204", schema: "~"}}, bodies)
}

func TestOperations_TheBodyIsTheJSONMediaType_ApplicationJSONFirst_ThenPlusJSON_ThenWildcards(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            text/plain: {schema: {type: string}}
            application/vnd.pets+json: {schema: {$ref: '#/components/schemas/Other'}}
            application/json; charset=utf-8: {schema: {$ref: '#/components/schemas/Pet'}}
        "201":
          content:
            application/vnd.zoo+json: {schema: {$ref: '#/components/schemas/Other'}}
            application/problem+json: {schema: {$ref: '#/components/schemas/Pet'}}
        "202":
          content:
            '*/*': {schema: {$ref: '#/components/schemas/Pet'}}
        "203":
          content:
            application/*: {schema: {$ref: '#/components/schemas/Pet'}}
        "204": {description: none}
        "205":
          content:
            text/html: {schema: {type: string}}
components:
  schemas:
    Pet: {type: string}
    Other: {type: integer}
`)

	assert.Equal(t, []declaredBody{
		{path: "paths;/pets;get;responses;200", body: "GET /pets 200", schema: "openapi_response:Pet"},
		{path: "paths;/pets;get;responses;201", body: "GET /pets 201", schema: "openapi_response:Pet"},
		{path: "paths;/pets;get;responses;202", body: "GET /pets 202", schema: "openapi_response:Pet"},
		{path: "paths;/pets;get;responses;203", body: "GET /pets 203", schema: "openapi_response:Pet"},
		{path: "paths;/pets;get;responses;204", body: "GET /pets 204", schema: "~"},
	}, bodies)
}

func TestOperations_AMediaTypeWithoutSchema_IsAny(t *testing.T) {
	content := `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            application/json: {}
`

	assert.Equal(t, contract.Schema{Type: model.AnyType}, operationSchema(t, content, "openapi_response", "GET /pets 200"))
}

func TestOperations_RequestBodies_FollowTheSameRule_OnMethodsThatTakeOne(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.1.0
paths:
  /pets:
    post:
      requestBody:
        required: false
        content:
          application/json: {schema: {$ref: '#/components/schemas/Pet'}}
      responses:
        "201": {}
    put:
      requestBody:
        content:
          multipart/form-data: {schema: {type: object}}
      responses:
        "204": {}
    get:
      requestBody:
        content:
          application/json: {schema: {type: string}}
      responses:
        "204": {}
components:
  schemas:
    Pet: {type: string}
`)

	assert.Equal(t, []declaredBody{
		{path: "paths;/pets;get;responses;204", body: "GET /pets 204", schema: "~"},
		{path: "paths;/pets;post;requestBody", body: "POST /pets request", schema: "openapi_request:Pet"},
		{path: "paths;/pets;post;responses;201", body: "POST /pets 201", schema: "~"},
		{path: "paths;/pets;put;responses;204", body: "PUT /pets 204", schema: "~"},
	}, bodies)
}

func TestOperations_AnInlineBody_IsNamedAfterItsOperation(t *testing.T) {
	content := `openapi: 3.1.0
paths:
  /owners/{ownerId}/pet:
    get:
      operationId: ownerPet
      responses:
        "200":
          content:
            application/json:
              schema: {type: array, items: {type: string}}
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: {type: object, properties: {name: {type: string}}}
      responses:
        "201": {}
`

	bodies := declaredBodies(t, content)

	assert.Equal(t, []declaredBody{
		{path: "paths;/owners/{ownerId}/pet;get;responses;200", body: "GET /owners/*/pet 200", schema: "openapi_response:GET /owners/{ownerId}/pet 200"},
		{path: "paths;/pets;post;requestBody", body: "POST /pets request", schema: "openapi_request:POST /pets request"},
		{path: "paths;/pets;post;responses;201", body: "POST /pets 201", schema: "~"},
	}, bodies)
	assert.Equal(t, contract.Schema{Type: model.ArrayType, Items: &contract.Schema{Type: model.StringType}},
		operationSchema(t, content, "openapi_response", "GET /owners/{ownerId}/pet 200"))
	assert.Equal(t, `["GET /owners/{ownerId}/pet 200"]`, model.FieldName("GET /owners/{ownerId}/pet 200", ""))
	assert.Equal(t, "POST /pets request.name", model.FieldName("POST /pets request", "name"))
}

func TestOperations_ComponentResponsesRequestBodiesAndPathItems_AreFollowed(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.1.0
paths:
  /pets:
    $ref: '#/components/pathItems/Pets'
  /animals:
    $ref: '#/paths/~1pets'
components:
  pathItems:
    Pets:
      post:
        requestBody: {$ref: '#/components/requestBodies/NewPet'}
        responses:
          "404": {$ref: '#/components/responses/Missing'}
  requestBodies:
    NewPet:
      content:
        application/json: {schema: {type: string}}
  responses:
    Missing: {$ref: '#/components/responses/Problem'}
    Problem:
      content:
        application/problem+json: {schema: {type: string}}
`)

	assert.Equal(t, []declaredBody{
		{path: "paths;/animals;post;requestBody", body: "POST /animals request", schema: "openapi_request:POST /animals request"},
		{path: "paths;/animals;post;responses;404", body: "POST /animals 404", schema: "openapi_response:POST /animals 404"},
		{path: "paths;/pets;post;requestBody", body: "POST /pets request", schema: "openapi_request:POST /pets request"},
		{path: "paths;/pets;post;responses;404", body: "POST /pets 404", schema: "openapi_response:POST /pets 404"},
	}, bodies)
}

func TestOperations_TheRootPath_IsTheEndpointSlash(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.1.0
paths:
  /:
    get:
      responses:
        "204": {description: none}
`)

	assert.Equal(t, []declaredBody{{path: "paths;/;get;responses;204", body: "GET / 204", schema: "~"}}, bodies)
}

func TestOperations_AQueryWithARequestBody_DeclaresTheRequest(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.2.0
paths:
  /pets:
    query:
      requestBody:
        content:
          application/json:
            schema: {type: object, properties: {name: {type: string}}}
      responses:
        "204": {description: none}
`)

	assert.Equal(t, []declaredBody{
		{path: "paths;/pets;query;requestBody", body: "QUERY /pets request", schema: "openapi_request:QUERY /pets request"},
		{path: "paths;/pets;query;responses;204", body: "QUERY /pets 204", schema: "~"},
	}, bodies)
}

func TestOperations_AMediaTypeWithParameters_IsLocatedWithoutThem(t *testing.T) {
	_, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            application/json; charset=utf-8:
              schema: {$ref: '#/components/schemas/Ghost'}
`}}, protocol.Declarations{})

	require.NoError(t, err)
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.ref_unresolved",
		Path:      "paths;/pets;get;responses;200;content;application/json;schema",
		Source:    "openapi.yaml",
		Details:   map[string]any{"ref": "#/components/schemas/Ghost"},
	}}, violations)
}

func TestOperations_ABodyThatIsARefOrNull_IsNamedAfterItsOperation(t *testing.T) {
	content := `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                anyOf: [{$ref: '#/components/schemas/Pet'}, {type: 'null'}]
components:
  schemas:
    Pet: {type: object, properties: {name: {type: string}}}
`

	declarations := operationDeclarations(t, content)

	assert.Equal(t, []declaredBody{{path: "paths;/pets;get;responses;200", body: "GET /pets 200", schema: "openapi_response:GET /pets 200"}}, declaredBodies(t, content))
	assert.Equal(t, []protocol.SchemaDeclaration{
		{Source: "openapi.yaml", Namespace: "openapi_response", Name: "GET /pets 200", Schema: contract.Schema{Ref: "Pet", Nullable: true}},
		{Source: "openapi.yaml", Namespace: "openapi_response", Name: "Pet", Schema: contract.Schema{
			Type: model.ObjectType, Properties: map[string]contract.Schema{"name": {Type: model.StringType, Optional: true}},
		}},
	}, declarations.Schemas)
}

func TestOperations_APathItemsOtherKeys_AreIgnored_AndItsMethodsDeclared(t *testing.T) {
	bodies := declaredBodies(t, `openapi: 3.2.0
paths:
  /pets:
    summary: Pets
    description: Every pet
    servers: [{url: 'https://api.example.com'}]
    parameters: [{name: limit, in: query}]
    x-owner: {team: pets}
    trace: {responses: {"204": {}}}
    connect: 5
    get:
      responses:
        "204": {description: none}
  /owners:
    $ref: '#/components/pathItems/Owners'
components:
  pathItems:
    Owners:
      summary: Owners
      parameters: [{name: limit, in: query}]
      x-owner: owners
      delete:
        responses:
          "204": {description: none}
`)

	assert.Equal(t, []declaredBody{
		{path: "paths;/owners;delete;responses;204", body: "DELETE /owners 204", schema: "~"},
		{path: "paths;/pets;get;responses;204", body: "GET /pets 204", schema: "~"},
	}, bodies)
}

func TestOperations_AMalformedOperation_IsAReadErrorAtItsLine(t *testing.T) {
	_, _, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: "openapi: 3.1.0\npaths:\n  /pets:\n    summary: Pets\n    get:\n      responses: 5\n"}}, protocol.Declarations{})

	assert.ErrorContains(t, err, "malformed contract file: openapi.yaml: [6:18] int was used where mapping is expected")
}
