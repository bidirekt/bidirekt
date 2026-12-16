package integration_test

import (
	"encoding/json"
	"net/http"
)

type openAPITypeUnionsLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type openAPITypeUnionsVerdict struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]openAPITypeUnionsLeaf `json:"endpoints"`
	} `json:"results"`
}

const openAPITypeUnionsProvider = `openapi: 3.1.0
paths:
  /payments/{paymentId}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Payment'}
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Pet'}
      responses:
        "204": {description: Adopted}
components:
  schemas:
    Payment:
      type: object
      required: [id, amount]
      properties:
        id: {type: [string, integer]}
        amount:
          oneOf:
            - {type: string}
            - {type: number, format: double}
    Pet:
      type: object
      required: [petType]
      properties:
        petType: {type: string}
      discriminator:
        propertyName: petType
        mapping:
          dog: Dog
          cat: Cat
    Dog:
      allOf:
        - $ref: '#/components/schemas/Pet'
        - properties:
            barks: {type: boolean}
    Cat:
      allOf:
        - $ref: '#/components/schemas/Pet'
        - properties:
            lives: {type: integer}
`

const openAPITypeUnionsConsumerReadingTheID = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /payments/*:
        get:
          responses:
            200: Payment
schemas:
  Payment:
    type: object
    properties:
      id:
        type: union
        members:
          string: { type: string }
          integer: { type: integer }
`

const openAPITypeUnionsConsumerReadingTheAmountAsANumber = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /payments/*:
        get:
          responses:
            200: Payment
schemas:
  Payment:
    type: object
    properties:
      amount:
        type: union
        members:
          string: { type: string }
          number: { type: number }
`

const openAPITypeUnionsConsumerSendingABird = `contract: bidirekt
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
      bird: { ref: Bird }
  Bird:
    type: object
    properties:
      petType: { type: string }
      wings: { type: integer }
`

func (this *IntegrationSuite) openAPITypeUnionsVerdict(consumer string) openAPITypeUnionsVerdict {
	for _, step := range [][2]string{
		{"/api/environments", `{"environment":"production"}`},
		{"/api/participants", `{"participant":"pets_api"}`},
		{"/api/participants", `{"participant":"pets_web"}`},
		{"/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"openapi.yaml", openAPITypeUnionsProvider})},
		{"/api/deployments", `{"participant":"pets_api","version":"1.0.0","environment":"production"}`},
		{"/api/contracts", this.publishBody("pets_web", "1.0.0", contractFragment{"web.yaml", consumer})},
	} {
		status, response := this.post(step[0], step[1])
		this.Require().Equalf(http.StatusOK, status, "POST %s: %s", step[0], response)
	}

	status, body := this.post("/api/can-i-deploy", `{"participant":"pets_web","version":"1.0.0","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy: %s", body)

	var verdict openAPITypeUnionsVerdict
	this.Require().NoError(json.Unmarshal([]byte(body), &verdict))

	return verdict
}

func (this *IntegrationSuite) TestOpenAPITypeUnions_ATypeList_IsReadAsAUnionOfItsTypes() {
	verdict := this.openAPITypeUnionsVerdict(openAPITypeUnionsConsumerReadingTheID)

	this.True(verdict.Deployable)
	this.Empty(verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPITypeUnions_AConsumerReadingAMemberTheOneOfLacks_Breaks() {
	verdict := this.openAPITypeUnionsVerdict(openAPITypeUnionsConsumerReadingTheAmountAsANumber)

	this.False(verdict.Deployable)
	this.Equal(map[string]map[string]map[string][]openAPITypeUnionsLeaf{
		"/payments/*": {"get": {"200": {
			{Reason: "property_member_missing_in_provider", Role: "consumer", Details: map[string]string{
				"property":      "$.amount",
				"member":        "number",
				"consumerField": "Payment.amount",
				"providerField": "Payment.amount",
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
			}},
		}}},
	}, verdict.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestOpenAPITypeUnions_AConsumerSendingAChildTheBaseLacks_Breaks() {
	verdict := this.openAPITypeUnionsVerdict(openAPITypeUnionsConsumerSendingABird)

	this.False(verdict.Deployable)
	this.Equal(map[string]map[string]map[string][]openAPITypeUnionsLeaf{
		"/pets": {"post": {"request": {
			{Reason: "property_member_missing_in_provider", Role: "consumer", Details: map[string]string{
				"property":      "$",
				"member":        "bird",
				"consumerField": "Pet",
				"providerField": "Pet",
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
			}},
		}}},
	}, verdict.Results["pets_api"].Endpoints)
}
