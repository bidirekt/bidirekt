package integration_test

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
)

const openAPIRefusalsGhostRef = `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Ghost'}
`

const openAPIRefusalsTwoSpellingsOfOneEndpoint = `openapi: 3.1.0
paths:
  /pets/{name}:
    get:
      responses:
        "200": {description: by name}
  /pets/{id}:
    get:
      responses:
        "200": {description: by id}
`

const openAPIRefusalsDocument = `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "204": {description: none}
`

const openAPIRefusalsYAMLProvidingREST = `contract: bidirekt
provides:
  rest:
    /owners:
      get:
        responses:
          200: ~
`

const openAPIRefusalsYAMLBesideTheDocument = `contract: bidirekt
provides:
  graphql:
    graph: pets_graph
consumes:
  stock_api:
    rest:
      /stock:
        get:
          responses:
            200: ~
`

const openAPIRefusalsGraphQLSchema = `type Query {
  pet: Pet
}

type Pet {
  name: String
}
`

const openAPIRefusalsTypenameProperty = `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                type: object
                properties:
                  __typename: {type: string}
                  name: {type: string}
`

func (this *IntegrationSuite) publishForOpenAPIRefusals(files ...contractFragment) (int, string) {
	status, response := this.post("/api/participants", `{"participant":"pets_api"}`)
	this.Require().Equalf(http.StatusOK, status, "create participant: %s", response)

	return this.post("/api/contracts", this.publishBody("pets_api", "1.0.0", files...))
}

func (this *IntegrationSuite) TestOpenAPIRefusals_ARefToNothing_ComesAlone_WithoutAValidatorDuplicate() {
	status, body := this.publishForOpenAPIRefusals(contractFragment{"openapi.yaml", openAPIRefusalsGhostRef})

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"openapi.ref_unresolved","path":"paths;/pets;get;responses;200;content;application/json;schema","source":"openapi.yaml",`+
		`"details":{"ref":"#/components/schemas/Ghost"},`+
		`"text":[{"code":"\"$ref: #/components/schemas/Ghost\""},{"plain":" points to nothing at paths /pets get responses 200 content application/json schema"}]}`+
		`]}`, body)
	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestOpenAPIRefusals_TwoPathsOfOneEndpoint_AreADuplicateShowingBothPlaces() {
	status, body := this.publishForOpenAPIRefusals(contractFragment{"openapi.yaml", openAPIRefusalsTwoSpellingsOfOneEndpoint})

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"resource.duplicate","path":"paths;/pets/{name};get;responses;200","source":"openapi.yaml",`+
		`"details":{"resource":"provides GET /pets/* 200","declaredIn":"openapi.yaml","declaredAt":"paths;/pets/{id};get;responses;200"},`+
		`"text":[{"plain":"duplicate resource "},{"code":"\"provides GET /pets/* 200\""},{"plain":", declared at paths /pets/{name} get responses 200 and at paths /pets/{id} get responses 200"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestOpenAPIRefusals_AYAMLProvidingRESTBesideTheDocument_Conflicts() {
	status, body := this.publishForOpenAPIRefusals(
		contractFragment{"openapi.yaml", openAPIRefusalsDocument},
		contractFragment{"owners.yaml", openAPIRefusalsYAMLProvidingREST},
	)

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"openapi.provides_rest_conflict","path":"provides;rest","source":"owners.yaml","details":{"openapi":"openapi.yaml"},"text":[{"plain":"provides.rest conflicts with the OpenAPI openapi.yaml, which is this provider's REST contract"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) storedResourcesForOpenAPIRefusals() []string {
	rows, err := this.Pool.Query(context.Background(),
		`SELECT concat_ws(' ', r.direction, r.consumed_provider, r.protocol, r.body_role,
		                  rr.method, rr.endpoint, rr.response_status_code, gr.operation, gr.field, gr.interaction)
		   FROM resources r
		   LEFT JOIN rest_resources rr ON rr.resource_id = r.id
		   LEFT JOIN graphql_resources gr ON gr.resource_id = r.id
		  ORDER BY 1`)
	this.Require().NoError(err)

	resources, err := pgx.CollectRows(rows, pgx.RowTo[string])
	this.Require().NoError(err)

	return resources
}

func (this *IntegrationSuite) TestOpenAPIRefusals_YAMLConsumesAndGraphQLProvidesBesideTheDocument_AreAccepted() {
	status, body := this.publishForOpenAPIRefusals(
		contractFragment{"openapi.yaml", openAPIRefusalsDocument},
		contractFragment{"more.yaml", openAPIRefusalsYAMLBesideTheDocument},
		contractFragment{"schema.graphqls", openAPIRefusalsGraphQLSchema},
	)

	this.Equal(http.StatusOK, status, body)
	this.Equal([]string{
		"consumes stock_api rest output get /stock 200",
		"provides graphql input query pet arguments",
		"provides graphql output query pet returns",
		"provides rest output get /pets 204",
	}, this.storedResourcesForOpenAPIRefusals())
}

func (this *IntegrationSuite) TestOpenAPIRefusals_APropertyNamedTypename_IsAccepted() {
	status, body := this.publishForOpenAPIRefusals(contractFragment{"openapi.yaml", openAPIRefusalsTypenameProperty})

	this.Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"contract publish successful"}`, body)
}

func (this *IntegrationSuite) TestOpenAPIRefusals_ASecondDocument_IsRefused() {
	status, body := this.publishForOpenAPIRefusals(
		contractFragment{"b.json", `{"openapi": "3.1.0", "paths": {}}`},
		contractFragment{"a.yaml", openAPIRefusalsDocument},
	)

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"openapi.document_duplicate","path":"","source":"b.json","details":{"declaredIn":"a.yaml"},"text":[{"plain":"a second OpenAPI document, the first is a.yaml: send one per publish"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestOpenAPIRefusals_Swagger_IsRefused() {
	status, body := this.publishForOpenAPIRefusals(contractFragment{"swagger.yaml", "swagger: \"2.0\"\npaths: {}\n"})

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"openapi.swagger_unsupported","path":"swagger","source":"swagger.yaml","details":{"version":"2.0"},"text":[{"plain":"Swagger 2.0 is not supported: convert it to OpenAPI 3.x"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestOpenAPIRefusals_ValidateAnswersTheSameViolations() {
	status, response := this.post("/api/participants", `{"participant":"pets_api"}`)
	this.Require().Equalf(http.StatusOK, status, "create participant: %s", response)

	status, body := this.post("/api/contracts/validate", `{"contracts":[{"source":"openapi.yaml","content":"openapi: 4.0.0\npaths: {}\n"}]}`)

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"openapi.version_unsupported","path":"openapi","source":"openapi.yaml","details":{"version":"4.0.0"},"text":[{"plain":"OpenAPI 4.0.0 is not supported: use 3.0, 3.1 or 3.2"}]}`+
		`]}`, body)
}
