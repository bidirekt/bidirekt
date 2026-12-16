package integration_test

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
)

type openAPIImportLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type openAPIImportVerdict struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]openAPIImportLeaf `json:"endpoints"`
	} `json:"results"`
}

const openAPIImport30YAML = `openapi: 3.0.3
info: {title: pets_api, version: 1.0.0}
servers:
  - url: https://api.example.com/v1
paths:
  /pets/{petId}:
    get:
      parameters:
        - {name: petId, in: path, required: true, schema: {type: integer}}
      responses:
        "200":
          description: The pet
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
        default:
          description: An error
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/NewPet'}
      responses:
        "201":
          description: The created pet
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
components:
  schemas:
    Pet:
      type: object
      required: [id, name]
      properties:
        id: {type: integer, format: int64, readOnly: true}
        name: {type: string}
        tag: {type: string, nullable: true}
    NewPet:
      type: object
      required: [name]
      properties:
        name: {type: string}
        tag: {type: string}
`

const openAPIImport31JSON = `{
  "openapi": "3.1.0",
  "info": {"title": "pets_api", "version": "1.0.0"},
  "paths": {
    "/pets/{petId}": {
      "get": {
        "responses": {
          "200": {
            "description": "The pet",
            "content": {"application/json": {"schema": {"$ref": "#/components/schemas/Pet"}}}
          }
        }
      }
    },
    "/pets": {
      "post": {
        "requestBody": {
          "content": {"application/json": {"schema": {"$ref": "#/components/schemas/NewPet"}}}
        },
        "responses": {
          "201": {
            "description": "The created pet",
            "content": {"application/json": {"schema": {"$ref": "#/components/schemas/Pet"}}}
          }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "Pet": {
        "type": "object",
        "required": ["id", "name"],
        "properties": {
          "id": {"type": "integer"},
          "name": {"type": "string"},
          "tag": {"type": ["string", "null"]}
        }
      },
      "NewPet": {
        "type": "object",
        "required": ["name"],
        "properties": {"name": {"type": "string"}}
      }
    }
  }
}`

const openAPIImport32YAML = `openapi: 3.2.0
info: {title: pets_api, version: 1.0.0}
paths:
  /pets/{petId}:
    get:
      responses:
        "200":
          description: The pet
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/NewPet'}
      responses:
        "201":
          description: The created pet
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
    query:
      requestBody:
        content:
          application/json:
            schema: {type: object, properties: {name: {type: string}}}
      responses:
        "200":
          description: The pets found
          content:
            application/json:
              schema: {type: array, items: {$ref: '#/components/schemas/Pet'}}
components:
  schemas:
    Pet:
      type: object
      required: [id, name]
      properties:
        id: {type: integer}
        name: {type: string}
        tag: {type: [string, "null"]}
    NewPet:
      type: object
      required: [name]
      properties:
        name: {type: string}
`

const openAPIImportSpringdocJSON = `{
  "openapi": "3.0.1",
  "info": {"title": "OpenAPI definition", "version": "v0"},
  "servers": [{"url": "http://localhost:8080", "description": "Generated server url"}],
  "paths": {
    "/pets": {
      "post": {
        "operationId": "create",
        "requestBody": {
          "content": {"application/json": {"schema": {"$ref": "#/components/schemas/NewPet"}}},
          "required": true
        },
        "responses": {
          "201": {
            "description": "Created",
            "content": {"*/*": {"schema": {"$ref": "#/components/schemas/Pet"}}}
          }
        }
      }
    },
    "/pets/{petId}": {
      "get": {
        "operationId": "show",
        "parameters": [{"name": "petId", "in": "path", "required": true, "schema": {"type": "integer", "format": "int64"}}],
        "responses": {
          "200": {
            "description": "OK",
            "content": {"*/*": {"schema": {"$ref": "#/components/schemas/Pet"}}}
          }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "NewPet": {
        "required": ["name"],
        "type": "object",
        "properties": {"name": {"type": "string"}}
      },
      "Pet": {
        "required": ["id", "name"],
        "type": "object",
        "properties": {
          "id": {"type": "integer", "format": "int64"},
          "name": {"type": "string"}
        }
      }
    }
  }
}`

const openAPIImportAnchorsYAML = `openapi: 3.1.0
info: {title: pets_api, version: 1.0.0}
paths:
  /pets/{petId}:
    get:
      responses:
        "200": &pet
          description: The pet
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/NewPet'}
      responses:
        "201": *pet
components:
  schemas:
    Pet:
      type: object
      required: [id, name]
      properties:
        id: {type: integer}
        name: &name {type: string}
    NewPet:
      type: object
      required: [name]
      properties:
        name: *name
`

const openAPIImportConsumer = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet
      /pets:
        post:
          request: NewPet
          responses:
            201: Pet
schemas:
  Pet:
    type: object
    properties:
      id: { type: integer }
      name: { type: string }
  NewPet:
    type: object
    properties:
      name: { type: string }
`

const openAPIImportConsumerReadingAColor = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      name: { type: string }
      color: { type: string }
`

const openAPIImportOptionalTag = `openapi: 3.1.0
paths:
  /pets/{petId}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
components:
  schemas:
    Pet:
      type: object
      required: [name]
      properties:
        name: {type: string}
        tag: {type: string}
`

const openAPIImportConsumerRequiringTheTag = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      name: { type: string }
      tag: { type: string }
`

const openAPIImportQuery = `openapi: 3.2.0
paths:
  /pets/search:
    query:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/PetSearch'}
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/PetPage'}
components:
  schemas:
    PetSearch:
      type: object
      required: [name]
      properties:
        name: {type: string}
    PetPage:
      type: object
      required: [total]
      properties:
        total: {type: integer}
`

const openAPIImportConsumerQuerying = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets/search:
        query:
          request: PetSearch
          responses:
            200: PetPage
schemas:
  PetSearch:
    type: object
    properties:
      name: { type: string }
  PetPage:
    type: object
    properties:
      total: { type: integer }
`

const openAPIImportDottedName = `openapi: 3.1.0
paths:
  /pets/{petId}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
components:
  schemas:
    Pet:
      type: object
      required: [user.name]
      properties:
        user.name: {type: string}
`

const openAPIImportConsumerReadingTheDottedName = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      "user.name": { type: string }
`

const openAPIImportConsumerReadingAnotherDottedName = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      "user.mail": { type: string }
`

const openAPIImportRecursiveInheritance = `openapi: 3.1.0
paths:
  /nodes/{nodeId}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Node'}
components:
  schemas:
    Node:
      type: object
      required: [kind]
      properties:
        kind: {type: string}
        parent: {$ref: '#/components/schemas/Node'}
      discriminator:
        propertyName: kind
    Folder:
      allOf:
        - $ref: '#/components/schemas/Node'
        - type: object
          properties:
            children:
              type: array
              items: {$ref: '#/components/schemas/Node'}
    File:
      allOf:
        - $ref: '#/components/schemas/Node'
        - type: object
          properties:
            size: {type: integer}
`

const openAPIImportConsumerReadingANode = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /nodes/*:
        get:
          responses:
            200: Node
schemas:
  Node:
    type: object
    properties:
      kind: { type: string }
`

func (this *IntegrationSuite) mustPostForOpenAPIImport(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) canIDeployForOpenAPIImport(participant, version string) openAPIImportVerdict {
	status, body := this.post("/api/can-i-deploy", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy: %s", body)

	var verdict openAPIImportVerdict
	this.Require().NoError(json.Unmarshal([]byte(body), &verdict))

	return verdict
}

// deployOpenAPIProvider publishes the files as pets_api 1.0.0 and deploys them to production.
func (this *IntegrationSuite) deployOpenAPIProvider(files ...contractFragment) {
	this.mustPostForOpenAPIImport("/api/environments", `{"environment":"production"}`)
	this.mustPostForOpenAPIImport("/api/participants", `{"participant":"pets_api"}`)
	this.mustPostForOpenAPIImport("/api/participants", `{"participant":"pets_web"}`)
	this.mustPostForOpenAPIImport("/api/contracts", this.publishBody("pets_api", "1.0.0", files...))
	this.mustPostForOpenAPIImport("/api/deployments", `{"participant":"pets_api","version":"1.0.0","environment":"production"}`)
}

func (this *IntegrationSuite) consumerVerdictForOpenAPIImport(consumer string) openAPIImportVerdict {
	this.mustPostForOpenAPIImport("/api/contracts", this.publishBody("pets_web", "1.0.0", contractFragment{"web.yaml", consumer}))

	return this.canIDeployForOpenAPIImport("pets_web", "1.0.0")
}

func (this *IntegrationSuite) assertReadByTheYAMLConsumer(provider contractFragment) {
	this.deployOpenAPIProvider(provider)
	this.Equal([]contractFragment{provider}, this.contractContentForVersion("1.0.0"))

	verdict := this.consumerVerdictForOpenAPIImport(openAPIImportConsumer)

	this.True(verdict.Deployable)
	this.Empty(verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIImport_A30YAMLProvider_IsReadByAYAMLConsumer() {
	this.assertReadByTheYAMLConsumer(contractFragment{"openapi.yaml", openAPIImport30YAML})
}

func (this *IntegrationSuite) TestOpenAPIImport_A31JSONProvider_IsReadByAYAMLConsumer() {
	this.assertReadByTheYAMLConsumer(contractFragment{"openapi.json", openAPIImport31JSON})
}

func (this *IntegrationSuite) TestOpenAPIImport_A32YAMLProvider_IsReadLikeA31One() {
	this.assertReadByTheYAMLConsumer(contractFragment{"openapi.yml", openAPIImport32YAML})
}

func (this *IntegrationSuite) TestOpenAPIImport_ASpringdocProviderAnsweringAnyMediaType_IsReadAsJSON() {
	this.assertReadByTheYAMLConsumer(contractFragment{"api-docs.json", openAPIImportSpringdocJSON})
}

func (this *IntegrationSuite) TestOpenAPIImport_AProviderUsingYAMLAnchors_IsRefused() {
	this.mustPostForOpenAPIImport("/api/participants", `{"participant":"pets_api"}`)

	status, body := this.post("/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"openapi.yaml", openAPIImportAnchorsYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"malformed contract file: openapi.yaml: anchors and aliases are not supported"}`, body)
	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestOpenAPIImport_AConsumerReadingWhatTheDocumentDoesNotDeclare_Breaks() {
	this.deployOpenAPIProvider(contractFragment{"openapi.yaml", openAPIImport30YAML})

	verdict := this.consumerVerdictForOpenAPIImport(openAPIImportConsumerReadingAColor)

	this.False(verdict.Deployable)
	this.Equal(map[string]map[string]map[string][]openAPIImportLeaf{
		"/pets/*": {"get": {"200": {
			{Reason: "property_missing_in_provider", Role: "consumer", Details: map[string]string{
				"property":      "$.color",
				"consumerField": "Pet.color",
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
				"propertyType":  "string",
			}},
		}}},
	}, verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIImport_TheStoredContractHoldsTheFilesAsSent() {
	files := []contractFragment{
		{"openapi.json", openAPIImport31JSON},
		{"consumes.yaml", "contract: bidirekt\nconsumes:\n  stock_api:\n    rest:\n      /stock:\n        get:\n          responses:\n            200: ~\n"},
	}

	this.mustPostForOpenAPIImport("/api/participants", `{"participant":"pets_api"}`)
	this.mustPostForOpenAPIImport("/api/contracts", this.publishBody("pets_api", "1.0.0", files...))

	this.Equal(files, this.contractContentForVersion("1.0.0"))
}

func (this *IntegrationSuite) TestOpenAPIImport_APropertyOutsideRequired_BreaksAConsumerRequiringIt() {
	this.deployOpenAPIProvider(contractFragment{"openapi.yaml", openAPIImportOptionalTag})

	verdict := this.consumerVerdictForOpenAPIImport(openAPIImportConsumerRequiringTheTag)

	this.False(verdict.Deployable)
	this.Equal(map[string]map[string]map[string][]openAPIImportLeaf{
		"/pets/*": {"get": {"200": {
			{Reason: "property_optional_in_provider_required_in_consumer", Role: "consumer", Details: map[string]string{
				"property":      "$.tag",
				"consumerField": "Pet.tag",
				"providerField": "Pet.tag",
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
				"propertyType":  "string",
			}},
		}}},
	}, verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIImport_AQueryWithARequestBody_IsReadByAYAMLConsumerQuerying() {
	this.deployOpenAPIProvider(contractFragment{"openapi.yaml", openAPIImportQuery})

	verdict := this.consumerVerdictForOpenAPIImport(openAPIImportConsumerQuerying)

	this.True(verdict.Deployable)
	this.Empty(verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIImport_ADottedPropertyName_IsStoredQuoted_AndComparedByItsName() {
	this.deployOpenAPIProvider(contractFragment{"openapi.yaml", openAPIImportDottedName})

	rows, err := this.Pool.Query(context.Background(), `SELECT path FROM fields WHERE path <> '' ORDER BY path`)
	this.Require().NoError(err)
	paths, err := pgx.CollectRows(rows, pgx.RowTo[string])
	this.Require().NoError(err)
	this.Equal([]string{`["user.name"]`}, paths)

	verdict := this.consumerVerdictForOpenAPIImport(openAPIImportConsumerReadingTheDottedName)
	this.True(verdict.Deployable)
	this.Empty(verdict.Results["pets_api"].Endpoints)

	this.mustPostForOpenAPIImport("/api/contracts", this.publishBody("pets_web", "1.0.1", contractFragment{"web.yaml", openAPIImportConsumerReadingAnotherDottedName}))
	verdict = this.canIDeployForOpenAPIImport("pets_web", "1.0.1")
	this.False(verdict.Deployable)
	this.Equal(map[string]map[string]map[string][]openAPIImportLeaf{
		"/pets/*": {"get": {"200": {
			{Reason: "property_missing_in_provider", Role: "consumer", Details: map[string]string{
				"property":      `$["user.mail"]`,
				"consumerField": `Pet["user.mail"]`,
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
				"propertyType":  "string",
			}},
		}}},
	}, verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIImport_ARecursiveInheritanceBase_IsReadAsAnObjectByItsProperties() {
	this.deployOpenAPIProvider(contractFragment{"openapi.yaml", openAPIImportRecursiveInheritance})

	verdict := this.consumerVerdictForOpenAPIImport(openAPIImportConsumerReadingANode)

	this.True(verdict.Deployable)
	this.Empty(verdict.Results["pets_api"].Endpoints)
}
