package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showEnvironmentApiReaderEmail    = "show-environment-api-reader@x.com"
	showEnvironmentApiReaderPassword = "show-environment-api-reader-correct-horse"
	showEnvironmentApiAPIv1          = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
    /pets/*:
      get:
        responses:
          200: ~
`
	showEnvironmentApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	showEnvironmentApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var showEnvironmentApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showEnvironmentApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showEnvironmentApiSeed() {
	this.showEnvironmentApiPost("/api/environments", `{"environment":"staging"}`)
	this.showEnvironmentApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.showEnvironmentApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.showEnvironmentApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", showEnvironmentApiAPIv1}))
	this.showEnvironmentApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", showEnvironmentApiAPIv2}))
	this.showEnvironmentApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", showEnvironmentApiWeb}))
	this.showEnvironmentApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.showEnvironmentApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.showEnvironmentApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.showEnvironmentApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) showEnvironmentApiRead(path string) (status int, body string) {
	this.createActiveUser(showEnvironmentApiReaderEmail, model.PermissionRead, showEnvironmentApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(showEnvironmentApiReaderEmail, showEnvironmentApiReaderPassword))

	return status, showEnvironmentApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestShowEnvironmentApi_AnswersWhatThePageShowsToAReader() {
	this.showEnvironmentApiSeed()

	status, body := this.showEnvironmentApiRead("/api/show-environment?id=2")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "environment shown",
  "environment": {
    "id": 2,
    "name": "production",
    "running": 2,
    "lastDeployedAt": "<time>",
    "deployments": 2,
    "checks": 1
  },
  "blocked": 1,
  "name": "",
  "running": [
    {
      "participant": "petstore_api",
      "version": "1.0.0",
      "deployedAt": "<time>"
    },
    {
      "participant": "petstore_web",
      "version": "1.0.0",
      "deployedAt": "<time>"
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 2
}`, body)
}

func (this *IntegrationSuite) TestShowEnvironmentApi_FiltersTheRunningByName() {
	this.showEnvironmentApiSeed()

	status, body := this.showEnvironmentApiRead("/api/show-environment?id=2&name=web")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "environment shown",
  "environment": {
    "id": 2,
    "name": "production",
    "running": 2,
    "lastDeployedAt": "<time>",
    "deployments": 2,
    "checks": 1
  },
  "blocked": 1,
  "name": "web",
  "running": [
    {
      "participant": "petstore_web",
      "version": "1.0.0",
      "deployedAt": "<time>"
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestShowEnvironmentApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"":             "invalid id",
		"?id=x":        "invalid id",
		"?id=2&page=0": "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-environment" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowEnvironmentApi_UnknownEnvironmentOrPageIsNotFound() {
	this.showEnvironmentApiSeed()

	for query, message := range map[string]string{
		"?id=99":       "environment not found",
		"?id=2&page=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-environment" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowEnvironmentApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-environment?id=2", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
