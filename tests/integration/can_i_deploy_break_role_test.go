package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
)

const breakRoleAPIContract = `contract: bidirekt
provides:
  rest:
    /pets/*:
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

const breakRoleWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
      photoUrl:
        type: string
`

func (this *IntegrationSuite) mustPostForBreakRole(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) canIDeployForBreakRole(participant, version string) checkAnswer {
	status, body := this.post("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy %s %s: %s", participant, version, body)

	var parsed checkAnswer
	this.Require().NoError(json.Unmarshal([]byte(body), &parsed))

	return parsed
}

func (this *IntegrationSuite) TestBreakRole_ReplayedVerdictTakesTheRoleOfTheCurrentCheck() {
	this.mustPostForBreakRole("/api/environments", `{"environment":"production"}`)
	this.mustPostForBreakRole("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForBreakRole("/api/participants", `{"participant":"petstore_web"}`)
	this.mustPostForBreakRole("/api/contracts",
		this.publishBody("petstore_api", "4.0.0", contractFragment{"api.yaml", breakRoleAPIContract}))
	this.mustPostForBreakRole("/api/deployments",
		`{"participant":"petstore_api","version":"4.0.0","environment":"production"}`)
	this.mustPostForBreakRole("/api/contracts",
		this.publishBody("petstore_web", "2.0.0", contractFragment{"web.yaml", breakRoleWebContract}))

	details := map[string]string{
		"property":      "$.photoUrl",
		"consumerName":  "petstore_web",
		"providerName":  "petstore_api",
		"propertyType":  "string",
		"consumerField": "Pet.photoUrl",
	}

	fromTheConsumer := this.canIDeployForBreakRole("petstore_web", "2.0.0")
	this.Equal([]breakJSON{{Reason: "property_missing_in_provider", Role: "consumer", Details: details}},
		fromTheConsumer.Results["petstore_api"].Breaks["GET /pets/*"]["response 200"])

	this.mustPostForBreakRole("/api/deployments",
		`{"participant":"petstore_web","version":"2.0.0","environment":"production"}`)

	fromTheProvider := this.canIDeployForBreakRole("petstore_api", "4.0.0")
	this.Equal([]breakJSON{{Reason: "property_missing_in_provider", Role: "provider", Details: details}},
		fromTheProvider.Results["petstore_web"].Breaks["GET /pets/*"]["response 200"])

	this.Equal(1, this.countRows("compatibility_verdicts"))

	var storedBreaks string
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT breaks::text FROM compatibility_verdicts`).Scan(&storedBreaks))
	this.JSONEq(`[{
		"rest": {
			"endpoint": "/pets/*",
			"method": "get",
			"interaction": "200"
		},
		"reason": "property_missing_in_provider",
		"details": {
			"property": "$.photoUrl",
			"consumerField": "Pet.photoUrl",
			"consumerName": "petstore_web",
			"providerName": "petstore_api",
			"propertyType": "string"
		}
	}]`, storedBreaks)
}
