package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
)

const interactionNotFoundProviderYAML = `contract: bidirekt
provides:
  rest:
    /newsletter/unsubscribe:
      post:
        responses:
          204: ~
    /users/*/restore:
      post:
        responses:
          404: ~
          204: ~
    /files:
      post:
        request: ~
`

const interactionNotFoundProviderAnswering200YAML = `contract: bidirekt
provides:
  rest:
    /newsletter/unsubscribe:
      post:
        responses:
          200: ~
          204: ~
`

const interactionNotFoundConsumerYAML = `contract: bidirekt
consumes:
  api:
    rest:
      /newsletter/unsubscribe:
        post:
          responses:
            200: ~
        delete:
          responses:
            204: ~
      /users/*/restore:
        post:
          request: ~
          responses:
            204: ~
      /files:
        post:
          responses:
            201: ~
      /ghosts:
        get:
          responses:
            200: ~
`

const interactionNotFoundConsumerBreaks = `{
  "POST /newsletter/unsubscribe": {
    "response 200": [{"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "204"}}]
  },
  "DELETE /newsletter/unsubscribe": {
    "response 204": [{"reason": "provider_resource_not_found", "role": "consumer"}]
  },
  "POST /users/*/restore": {
    "request": [{"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "204, 404"}}]
  },
  "POST /files": {
    "response 201": [{"reason": "provider_resource_interaction_not_found", "role": "consumer"}]
  },
  "GET /ghosts": {
    "response 200": [{"reason": "provider_resource_not_found", "role": "consumer"}]
  }
}`

const interactionNotFoundUnsubscribeConsumerYAML = `contract: bidirekt
consumes:
  api:
    rest:
      /newsletter/unsubscribe:
        post:
          responses:
            200: ~
`

const interactionNotFoundPetsProviderYAML = `contract: bidirekt
provides:
  rest:
    /newsletter/unsubscribe:
      post:
        responses:
          204: ~
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
`

const interactionNotFoundPetsConsumerYAML = `contract: bidirekt
consumes:
  api:
    rest:
      /newsletter/unsubscribe:
        post:
          responses:
            200: ~
      /pets:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
      name:
        type: string
`

func (this *IntegrationSuite) mustPostForInteractionNotFound(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) setupForInteractionNotFound(environments ...string) {
	for _, environment := range environments {
		this.mustPostForInteractionNotFound("/api/environments", `{"environment":"`+environment+`"}`)
	}

	this.mustPostForInteractionNotFound("/api/participants", `{"participant":"api"}`)
	this.mustPostForInteractionNotFound("/api/participants", `{"participant":"site"}`)
}

func (this *IntegrationSuite) publishForInteractionNotFound(participant, version, content string) {
	this.mustPostForInteractionNotFound("/api/contracts",
		this.publishBody(participant, version, contractFragment{"api.yaml", content}))
}

func (this *IntegrationSuite) deployForInteractionNotFound(participant, version, environment string) {
	this.mustPostForInteractionNotFound("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForInteractionNotFound(path, body string) (checkAnswer, string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)

	var parsed checkAnswer
	this.Require().NoError(json.Unmarshal([]byte(response), &parsed))

	return parsed, response
}

func (this *IntegrationSuite) canIDeployAndValidateSiteForInteractionNotFound(content string) map[string]checkAnswer {
	canIDeploy, _ := this.checkForInteractionNotFound("/api/can-i-deploy",
		`{"participant":"site","version":"1","environment":"production"}`)

	body, err := json.Marshal(struct {
		Participant string             `json:"participant"`
		Environment string             `json:"environment"`
		Contracts   []contractFragment `json:"contracts"`
	}{"site", "production", []contractFragment{{"api.yaml", content}}})
	this.Require().NoError(err)

	validate, _ := this.checkForInteractionNotFound("/api/contracts/validate", string(body))

	return map[string]checkAnswer{"can-i-deploy": canIDeploy, "validate": validate}
}

func (this *IntegrationSuite) TestCanIDeploy_ConsumerOfAMethodTheProviderDeclaresDifferently_IsInteractionNotFound() {
	this.setupForInteractionNotFound("production")
	this.publishForInteractionNotFound("api", "1", interactionNotFoundProviderYAML)
	this.deployForInteractionNotFound("api", "1", "production")
	this.publishForInteractionNotFound("site", "1", interactionNotFoundConsumerYAML)

	for name, response := range this.canIDeployAndValidateSiteForInteractionNotFound(interactionNotFoundConsumerYAML) {
		this.False(response.Deployable, name)
		this.False(response.Results["api"].Deployable, name)
		this.JSONEq(interactionNotFoundConsumerBreaks, breaksJSON(response.Results["api"].Breaks), name)
	}
}

func (this *IntegrationSuite) TestCanIDeploy_InteractionNotFound_ListsTheStatusesOfTheDeployedVersion() {
	this.setupForInteractionNotFound("production")
	this.publishForInteractionNotFound("api", "1", interactionNotFoundProviderYAML)
	this.deployForInteractionNotFound("api", "1", "production")
	this.publishForInteractionNotFound("api", "2", interactionNotFoundProviderAnswering200YAML)
	this.publishForInteractionNotFound("site", "1", interactionNotFoundUnsubscribeConsumerYAML)

	for name, response := range this.canIDeployAndValidateSiteForInteractionNotFound(interactionNotFoundUnsubscribeConsumerYAML) {
		this.False(response.Deployable, name)
		this.JSONEq(`{"POST /newsletter/unsubscribe": {"response 200": [
			{"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "204"}}
		]}}`, breaksJSON(response.Results["api"].Breaks), name)
	}
}

func (this *IntegrationSuite) TestCanIDeploy_ProviderNotDeployedInTheEnvironment_IsNotDeployed() {
	this.setupForInteractionNotFound("production", "staging")
	this.publishForInteractionNotFound("api", "1", interactionNotFoundProviderYAML)
	this.deployForInteractionNotFound("api", "1", "staging")
	this.publishForInteractionNotFound("site", "1", interactionNotFoundUnsubscribeConsumerYAML)

	for name, response := range this.canIDeployAndValidateSiteForInteractionNotFound(interactionNotFoundUnsubscribeConsumerYAML) {
		this.False(response.Deployable, name)
		this.JSONEq(`{"POST /newsletter/unsubscribe": {"response 200": [
			{"reason": "provider_resource_not_deployed_in_environment", "role": "consumer"}
		]}}`, breaksJSON(response.Results["api"].Breaks), name)
	}
}

func (this *IntegrationSuite) TestCanIDeploy_InteractionNotFound_StaysLiveBesideACachedVerdict() {
	this.setupForInteractionNotFound("production")
	this.publishForInteractionNotFound("api", "1", interactionNotFoundPetsProviderYAML)
	this.deployForInteractionNotFound("api", "1", "production")
	this.publishForInteractionNotFound("site", "1", interactionNotFoundPetsConsumerYAML)

	expectedBreaks := `{
		"POST /newsletter/unsubscribe": {"response 200": [
			{"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "204"}}
		]},
		"GET /pets": {"response 200": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {
				"property": "$.name", "consumerField": "Pet.name", "consumerName": "site", "providerName": "api", "propertyType": "string"
			}}
		]}
	}`

	first, firstBody := this.checkForInteractionNotFound("/api/can-i-deploy",
		`{"participant":"site","version":"1","environment":"production"}`)
	this.False(first.Deployable)
	this.JSONEq(expectedBreaks, breaksJSON(first.Results["api"].Breaks))

	var storedBreaks string
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT breaks::text FROM compatibility_verdicts`).Scan(&storedBreaks))
	this.JSONEq(`[{"rest": {"endpoint": "/pets", "method": "get", "interaction": "200"}, "reason": "property_missing_in_provider", "details": {
		"property": "$.name", "consumerField": "Pet.name", "consumerName": "site", "providerName": "api", "propertyType": "string"
	}}]`, storedBreaks)

	_, secondBody := this.checkForInteractionNotFound("/api/can-i-deploy",
		`{"participant":"site","version":"1","environment":"production"}`)
	this.Equal(firstBody, secondBody)

	this.Equal(2, this.countRows("compatibility_checks"))
	this.Equal(1, this.countRows("compatibility_verdicts"))
}
