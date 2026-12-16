package integration_test

import (
	"encoding/json"
	"net/http"
)

type openAPIUnionsLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type openAPIUnionsVerdict struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]openAPIUnionsLeaf `json:"endpoints"`
	} `json:"results"`
}

const openAPIUnionsProvider = `openapi: 3.0.3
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
            schema: {$ref: '#/components/schemas/Pet'}
      responses:
        "204": {description: Adopted}
  /owners/{ownerId}/pet:
    get:
      responses:
        "200":
          description: The pets of the owner
          content:
            application/json:
              schema:
                type: array
                items: {$ref: '#/components/schemas/Pet'}
components:
  schemas:
    Pet:
      type: object
      required: [petType, name]
      properties:
        petType: {type: string}
        name: {type: string}
      discriminator:
        propertyName: petType
        mapping:
          dog: '#/components/schemas/Dog'
          cat: '#/components/schemas/Cat'
    Dog:
      allOf:
        - $ref: '#/components/schemas/Pet'
        - type: object
          required: [barks]
          properties:
            barks: {type: boolean}
    Cat:
      allOf:
        - $ref: '#/components/schemas/Pet'
        - type: object
          properties:
            lives: {type: integer}
`

const openAPIUnionsConsumerReadingTheBase = `contract: bidirekt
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
      petType: { type: string }
      name: { type: string }
`

const openAPIUnionsConsumerSendingADog = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets:
        post:
          request: Pet
          responses:
            204: ~
schemas:
  Pet:
    type: union
    members:
      dog: { ref: Dog }
  Dog:
    type: object
    properties:
      petType: { type: string }
      name: { type: string }
      barks: { type: boolean }
`

const openAPIUnionsConsumerSendingAnObject = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets:
        post:
          request: Pet
          responses:
            204: ~
schemas:
  Pet:
    type: object
    properties:
      petType: { type: string }
      name: { type: string }
`

const openAPIUnionsConsumerReadingAnObject = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /owners/*/pet:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      name: { type: string }
`

func (this *IntegrationSuite) openAPIUnionsVerdict(consumer string) openAPIUnionsVerdict {
	for _, step := range [][2]string{
		{"/api/environments", `{"environment":"production"}`},
		{"/api/participants", `{"participant":"pets_api"}`},
		{"/api/participants", `{"participant":"pets_web"}`},
		{"/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"openapi.yaml", openAPIUnionsProvider})},
		{"/api/deployments", `{"participant":"pets_api","version":"1.0.0","environment":"production"}`},
		{"/api/contracts", this.publishBody("pets_web", "1.0.0", contractFragment{"web.yaml", consumer})},
	} {
		status, response := this.post(step[0], step[1])
		this.Require().Equalf(http.StatusOK, status, "POST %s: %s", step[0], response)
	}

	status, body := this.post("/api/can-i-deploy", `{"participant":"pets_web","version":"1.0.0","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy: %s", body)

	var verdict openAPIUnionsVerdict
	this.Require().NoError(json.Unmarshal([]byte(body), &verdict))

	return verdict
}

func (this *IntegrationSuite) TestOpenAPIUnions_AConsumerReadingAnInheritanceBaseAsAnObject_ReadsItsProperties() {
	verdict := this.openAPIUnionsVerdict(openAPIUnionsConsumerReadingTheBase)

	this.True(verdict.Deployable)
	this.Empty(verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIUnions_AConsumerSendingAChildAsAUnionMember_DoesNotBreak() {
	verdict := this.openAPIUnionsVerdict(openAPIUnionsConsumerSendingADog)

	this.True(verdict.Deployable)
	this.Empty(verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIUnions_AConsumerSendingAPlainObjectToAnInheritanceBase_IsATypeMismatch() {
	verdict := this.openAPIUnionsVerdict(openAPIUnionsConsumerSendingAnObject)

	this.False(verdict.Deployable)
	this.Equal(map[string]map[string]map[string][]openAPIUnionsLeaf{
		"/pets": {"post": {"request": {
			{Reason: "property_type_mismatch", Role: "consumer", Details: map[string]string{
				"property":             "$",
				"consumerField":        "Pet",
				"providerField":        "Pet",
				"consumerName":         "pets_web",
				"providerName":         "pets_api",
				"consumerPropertyType": "object",
				"providerPropertyType": "union",
			}},
		}}},
	}, verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPIUnions_ABreakOnAnInlineBody_NamesTheOperation() {
	verdict := this.openAPIUnionsVerdict(openAPIUnionsConsumerReadingAnObject)

	this.False(verdict.Deployable)
	this.Equal(map[string]map[string]map[string][]openAPIUnionsLeaf{
		"/owners/*/pet": {"get": {"200": {
			{Reason: "property_type_mismatch", Role: "consumer", Details: map[string]string{
				"property":             "$",
				"consumerField":        "Pet",
				"providerField":        `["GET /owners/{ownerId}/pet 200"]`,
				"consumerName":         "pets_web",
				"providerName":         "pets_api",
				"consumerPropertyType": "object",
				"providerPropertyType": "array<union>",
			}},
		}}},
	}, verdict.Results["pets_api"].Endpoints)
}
