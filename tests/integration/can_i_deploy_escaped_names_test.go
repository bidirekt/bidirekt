package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
)

type escapedNamesLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type escapedNamesResponse struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]escapedNamesLeaf `json:"endpoints"`
	} `json:"results"`
}

const escapedNamesProviderV1 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      user.name: { type: string }
      owner: { ref: com.acme.Owner }
  com.acme.Owner:
    type: object
    properties:
      first.name: { type: string }
`

const escapedNamesProviderV2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      owner: { ref: com.acme.Owner }
  com.acme.Owner:
    type: object
    properties:
      last: { type: string }
`

const escapedNamesConsumer = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      user.name: { type: string }
      owner: { ref: com.acme.Owner }
  com.acme.Owner:
    type: object
    properties:
      first.name: { type: string }
`

func (this *IntegrationSuite) mustPostForEscapedNames(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) canIDeployForEscapedNames(participant, version string) escapedNamesResponse {
	status, body := this.post("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy %s %s: %s", participant, version, body)

	var parsed escapedNamesResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &parsed))

	return parsed
}

func (this *IntegrationSuite) deployEscapedNames() {
	this.mustPostForEscapedNames("/api/environments", `{"environment":"production"}`)
	this.mustPostForEscapedNames("/api/participants", `{"participant":"pets_api"}`)
	this.mustPostForEscapedNames("/api/participants", `{"participant":"pets_web"}`)
	this.mustPostForEscapedNames("/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"api.yaml", escapedNamesProviderV1}))
	this.mustPostForEscapedNames("/api/deployments", `{"participant":"pets_api","version":"1.0.0","environment":"production"}`)
	this.mustPostForEscapedNames("/api/contracts", this.publishBody("pets_web", "1.0.0", contractFragment{"web.yaml", escapedNamesConsumer}))
	this.mustPostForEscapedNames("/api/deployments", `{"participant":"pets_web","version":"1.0.0","environment":"production"}`)
}

func (this *IntegrationSuite) TestCanIDeploy_NamesWithADotOnBothSides_AreCompared() {
	this.deployEscapedNames()

	fromTheConsumer := this.canIDeployForEscapedNames("pets_web", "1.0.0")
	this.True(fromTheConsumer.Deployable)
	this.Empty(fromTheConsumer.Results["pets_api"].Endpoints)

	fromTheProvider := this.canIDeployForEscapedNames("pets_api", "1.0.0")
	this.True(fromTheProvider.Deployable)
	this.Empty(fromTheProvider.Results["pets_web"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_ARemovedPropertyNamedWithADot_BreaksAtItsQuotedPath() {
	this.deployEscapedNames()
	this.mustPostForEscapedNames("/api/contracts", this.publishBody("pets_api", "2.0.0", contractFragment{"api.yaml", escapedNamesProviderV2}))

	got := this.canIDeployForEscapedNames("pets_api", "2.0.0")

	this.False(got.Deployable)
	this.Equal(map[string]map[string]map[string][]escapedNamesLeaf{
		"/pets": {"get": {"200": {
			{Reason: "property_missing_in_provider", Role: "provider", Details: map[string]string{
				"property":      `$.owner["first.name"]`,
				"consumerField": `["com.acme.Owner"]["first.name"]`,
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
				"propertyType":  "string",
			}},
			{Reason: "property_missing_in_provider", Role: "provider", Details: map[string]string{
				"property":      `$["user.name"]`,
				"consumerField": `Pet["user.name"]`,
				"consumerName":  "pets_web",
				"providerName":  "pets_api",
				"propertyType":  "string",
			}},
		}}},
	}, got.Results["pets_web"].Endpoints)
}

func (this *IntegrationSuite) TestPublishContract_NamesWithADot_AreStoredAtTheirQuotedPaths() {
	this.mustPostForEscapedNames("/api/participants", `{"participant":"pets_api"}`)
	this.mustPostForEscapedNames("/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"api.yaml", escapedNamesProviderV1}))

	rows, err := this.Pool.Query(context.Background(), `SELECT path FROM fields WHERE path LIKE '%name%' ORDER BY path`)
	this.Require().NoError(err)
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var path string
		this.Require().NoError(rows.Scan(&path))
		paths = append(paths, path)
	}
	this.Require().NoError(rows.Err())

	this.Equal([]string{`["first.name"]`, `["user.name"]`}, paths)
}
