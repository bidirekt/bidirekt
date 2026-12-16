package integration_test

import (
	"encoding/json"
	"net/http"
)

// The petstore demo: its provider publishes an OpenAPI, its web reads it with a Bidirekt YAML.
const petstoreOpenAPIV1 = `openapi: 3.1.0
info:
  title: petstore_api
  version: 1.0.0
paths:
  /pets/{petId}:
    get:
      parameters:
        - name: petId
          in: path
          required: true
          schema: { type: integer }
      responses:
        '200':
          description: The pet
          content:
            application/json:
              schema: { $ref: '#/components/schemas/Pet' }
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: { $ref: '#/components/schemas/NewPet' }
      responses:
        '201':
          description: The created pet
          content:
            application/json:
              schema: { $ref: '#/components/schemas/Pet' }
components:
  schemas:
    Pet:
      type: object
      properties:
        petId: { type: integer }
        name: { type: string }
        status: { type: string }
        weight: { type: number, format: float }
      required:
        - petId
        - name
        - status
        - weight
    NewPet:
      type: object
      properties:
        name: { type: string }
        ownerId: { type: integer }
      required:
        - name
        - ownerId
`

const petstoreOpenAPIV2 = `openapi: 3.1.0
info:
  title: petstore_api
  version: 2.0.0
paths:
  /pets/{petId}:
    get:
      parameters:
        - name: petId
          in: path
          required: true
          schema: { type: integer }
      responses:
        '200':
          description: The pet
          content:
            application/json:
              schema: { $ref: '#/components/schemas/Pet' }
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: { $ref: '#/components/schemas/NewPet' }
      responses:
        '201':
          description: The created pet
          content:
            application/json:
              schema: { $ref: '#/components/schemas/Pet' }
components:
  schemas:
    Pet:
      type: object
      properties:
        petId: { type: integer }
        name: { type: string }
        weight: { type: number, format: float }
      required:
        - petId
        - name
        - weight
    NewPet:
      type: object
      properties:
        name: { type: string }
        ownerId: { type: integer }
      required:
        - name
        - ownerId
`

const petstoreWebYAML = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet
      /pets:
        post:
          request: NewPet
          responses:
            201: CreatedPet

schemas:
  Pet:
    type: object
    properties:
      name:
        type: string
      status:
        type: string
  NewPet:
    type: object
    properties:
      name:
        type: string
      ownerId:
        type: integer
  CreatedPet:
    type: object
    properties:
      petId:
        type: integer
`

type petstoreLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type petstoreVerdict struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]petstoreLeaf `json:"endpoints"`
	} `json:"results"`
}

func (this *IntegrationSuite) mustPostForPetstore(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) petstoreProviderVerdict(version, openapi string) petstoreVerdict {
	this.mustPostForPetstore("/api/contracts", this.publishBody("petstore_api", version, contractFragment{"petstore_api.yaml", openapi}))

	status, body := this.post("/api/can-i-deploy", `{"participant":"petstore_api","version":"`+version+`","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy: %s", body)

	var verdict petstoreVerdict
	this.Require().NoError(json.Unmarshal([]byte(body), &verdict))

	return verdict
}

func (this *IntegrationSuite) TestPetstore_TheOpenAPIProvider_V1CanBeDeployed_V2BreaksOnPetStatus() {
	this.mustPostForPetstore("/api/environments", `{"environment":"production"}`)
	this.mustPostForPetstore("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForPetstore("/api/participants", `{"participant":"petstore_web"}`)
	this.mustPostForPetstore("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"petstore_web.yaml", petstoreWebYAML}))
	this.mustPostForPetstore("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)

	v1 := this.petstoreProviderVerdict("1.0.0", petstoreOpenAPIV1)
	this.True(v1.Deployable)
	this.Empty(v1.Results["petstore_web"].Endpoints)

	v2 := this.petstoreProviderVerdict("2.0.0", petstoreOpenAPIV2)
	this.False(v2.Deployable)
	this.Equal(map[string]map[string]map[string][]petstoreLeaf{
		"/pets/*": {"get": {"200": {
			{Reason: "property_missing_in_provider", Role: "provider", Details: map[string]string{
				"property":      "$.status",
				"consumerField": "Pet.status",
				"consumerName":  "petstore_web",
				"providerName":  "petstore_api",
				"propertyType":  "string",
			}},
		}}},
	}, v2.Results["petstore_web"].Endpoints)
}
