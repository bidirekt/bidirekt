package integration_test

import (
	"encoding/json"
	"net/http"
	"strings"
)

const recursiveSchemaAPIContract = `contract: bidirekt
provides:
  rest:
    /comments/*:
      get:
        responses:
          200: Comment
    /posts/*:
      get:
        responses:
          200: Post
schemas:
  Comment:
    type: object
    properties:
      text: { type: TEXT_TYPE }
      replies:
        type: array
        items: { ref: Comment }
  Post:
    type: object
    properties:
      title: { type: string }
      author: { ref: User }
  User:
    type: object
    properties:
      name: { type: string }
      posts:
        type: array
        items: { ref: Post }
`

const recursiveSchemaSPAContract = `contract: bidirekt
consumes:
  threads_api:
    rest:
      /comments/*:
        get:
          responses:
            200: Comment
      /posts/*:
        get:
          responses:
            200: Post
schemas:
  Comment:
    type: object
    properties:
      text: { type: string }
      replies:
        type: array
        items: { ref: Comment }
  Post:
    type: object
    properties:
      title: { type: string }
      author: { ref: User }
  User:
    type: object
    properties:
      name: { type: string }
      posts:
        type: array
        items: { ref: Post }
`

func recursiveSchemaAPI(textType string) string {
	return strings.Replace(recursiveSchemaAPIContract, "TEXT_TYPE", textType, 1)
}

func (this *IntegrationSuite) mustPostForRecursiveSchema(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) checkForRecursiveSchema(path, body string) checkAnswer {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)

	var parsed checkAnswer
	this.Require().NoError(json.Unmarshal([]byte(response), &parsed))

	return parsed
}

func (this *IntegrationSuite) canIDeployForRecursiveSchema(participant, version string) checkAnswer {
	return this.checkForRecursiveSchema("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
}

func (this *IntegrationSuite) validateForRecursiveSchema(participant, content string) checkAnswer {
	body, err := json.Marshal(struct {
		Participant string             `json:"participant"`
		Environment string             `json:"environment"`
		Contracts   []contractFragment `json:"contracts"`
	}{participant, "production", []contractFragment{{"contract.yaml", content}}})
	this.Require().NoError(err)

	return this.checkForRecursiveSchema("/api/contracts/validate", string(body))
}

func (this *IntegrationSuite) setupRecursiveSchemaPair() {
	this.mustPostForRecursiveSchema("/api/environments", `{"environment":"production"}`)
	this.mustPostForRecursiveSchema("/api/participants", `{"participant":"threads_api"}`)
	this.mustPostForRecursiveSchema("/api/participants", `{"participant":"threads_spa"}`)
	this.mustPostForRecursiveSchema("/api/contracts",
		this.publishBody("threads_api", "1.0.0", contractFragment{"api.yaml", recursiveSchemaAPI("string")}))
	this.mustPostForRecursiveSchema("/api/deployments",
		`{"participant":"threads_api","version":"1.0.0","environment":"production"}`)
	this.mustPostForRecursiveSchema("/api/contracts",
		this.publishBody("threads_spa", "1.0.0", contractFragment{"spa.yaml", recursiveSchemaSPAContract}))
	this.mustPostForRecursiveSchema("/api/deployments",
		`{"participant":"threads_spa","version":"1.0.0","environment":"production"}`)
}

func (this *IntegrationSuite) TestCanIDeploy_SameRecursiveSchemasOnBothSides_AreDeployable() {
	this.setupRecursiveSchemaPair()

	fromTheConsumer := this.canIDeployForRecursiveSchema("threads_spa", "1.0.0")
	this.True(fromTheConsumer.Deployable)
	this.Empty(fromTheConsumer.Results["threads_api"].Breaks)

	fromTheProvider := this.canIDeployForRecursiveSchema("threads_api", "1.0.0")
	this.True(fromTheProvider.Deployable)
	this.Empty(fromTheProvider.Results["threads_spa"].Breaks)

	validated := this.validateForRecursiveSchema("threads_spa", recursiveSchemaSPAContract)
	this.True(validated.Deployable)
	this.Empty(validated.Results["threads_api"].Breaks)
}

func (this *IntegrationSuite) TestCanIDeploy_DifferenceInsideARecursiveSchema_BreaksOnce() {
	this.setupRecursiveSchemaPair()

	expected := func(role string) breaksByPlace {
		return breaksByPlace{
			"GET /comments/*": {"response 200": {{
				Reason: "property_type_mismatch",
				Role:   role,
				Details: map[string]string{
					"property":             "$.text",
					"consumerField":        "Comment.text",
					"providerField":        "Comment.text",
					"consumerName":         "threads_spa",
					"providerName":         "threads_api",
					"consumerPropertyType": "string",
					"providerPropertyType": "integer",
				},
			}}},
		}
	}

	validated := this.validateForRecursiveSchema("threads_api", recursiveSchemaAPI("integer"))
	this.False(validated.Deployable)
	this.Equal(expected("provider"), validated.Results["threads_spa"].Breaks)

	this.mustPostForRecursiveSchema("/api/contracts",
		this.publishBody("threads_api", "2.0.0", contractFragment{"api.yaml", recursiveSchemaAPI("integer")}))

	published := this.canIDeployForRecursiveSchema("threads_api", "2.0.0")
	this.False(published.Deployable)
	this.Equal(expected("provider"), published.Results["threads_spa"].Breaks)
}
