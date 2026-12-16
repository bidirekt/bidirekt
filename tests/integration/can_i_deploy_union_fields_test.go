package integration_test

import (
	"encoding/json"
	"net/http"
)

type unionFieldsLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type unionFieldsResponse struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]unionFieldsLeaf `json:"endpoints"`
	} `json:"results"`
}

const unionFieldsProvider = `contract: bidirekt
provides:
  rest:
    /pets/*:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: union
    properties:
      name: { type: string }
    members:
      dog: { ref: Dog }
      cat: { ref: Cat }
  Dog:
    type: object
    properties:
      name: { type: string }
      barks: { type: boolean }
  Cat:
    type: object
    properties:
      name: { type: string }
      lives: { type: integer }
`

const unionFieldsConsumerReadingTheFields = `contract: bidirekt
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
`

const unionFieldsConsumerReadingAnUndeclaredField = `contract: bidirekt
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
      barks: { type: boolean }
`

func (this *IntegrationSuite) mustPostForUnionFields(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) canIDeployForUnionFields(consumer string) unionFieldsResponse {
	this.mustPostForUnionFields("/api/environments", `{"environment":"production"}`)
	this.mustPostForUnionFields("/api/participants", `{"participant":"pets_api"}`)
	this.mustPostForUnionFields("/api/participants", `{"participant":"pets_web"}`)
	this.mustPostForUnionFields("/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"api.yaml", unionFieldsProvider}))
	this.mustPostForUnionFields("/api/deployments", `{"participant":"pets_api","version":"1.0.0","environment":"production"}`)
	this.mustPostForUnionFields("/api/contracts", this.publishBody("pets_web", "1.0.0", contractFragment{"web.yaml", consumer}))

	status, body := this.post("/api/can-i-deploy", `{"participant":"pets_web","version":"1.0.0","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy: %s", body)

	var parsed unionFieldsResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &parsed))

	return parsed
}

func (this *IntegrationSuite) TestCanIDeploy_AConsumerReadingAUnionThatDeclaresFieldsAsAnObject_ReadsThem() {
	got := this.canIDeployForUnionFields(unionFieldsConsumerReadingTheFields)

	this.True(got.Deployable)
	this.Empty(got.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_AConsumerReadingAFieldTheUnionDoesNotDeclare_Breaks() {
	got := this.canIDeployForUnionFields(unionFieldsConsumerReadingAnUndeclaredField)

	this.False(got.Deployable)
	this.Equal(map[string]map[string]map[string][]unionFieldsLeaf{
		"/pets/*": {"get": {"200": {
			{Reason: "property_missing_in_provider", Role: "consumer", Details: map[string]string{
				"property":      "$.barks",
				"consumerField": "Pet.barks",
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
				"propertyType":  "boolean",
			}},
		}}},
	}, got.Results["pets_api"].Endpoints)
}
