package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listEnvironmentDeploymentsApiReaderEmail    = "list-environment-deployments-api-reader@x.com"
	listEnvironmentDeploymentsApiReaderPassword = "list-environment-deployments-api-reader-correct-horse"
	listEnvironmentDeploymentsApiAPIv1          = `contract: bidirekt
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
	listEnvironmentDeploymentsApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	listEnvironmentDeploymentsApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var listEnvironmentDeploymentsApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) listEnvironmentDeploymentsApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) listEnvironmentDeploymentsApiSeed() {
	this.listEnvironmentDeploymentsApiPost("/api/environments", `{"environment":"staging"}`)
	this.listEnvironmentDeploymentsApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.listEnvironmentDeploymentsApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.listEnvironmentDeploymentsApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", listEnvironmentDeploymentsApiAPIv1}))
	this.listEnvironmentDeploymentsApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", listEnvironmentDeploymentsApiAPIv2}))
	this.listEnvironmentDeploymentsApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", listEnvironmentDeploymentsApiWeb}))
	this.listEnvironmentDeploymentsApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.listEnvironmentDeploymentsApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.listEnvironmentDeploymentsApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.listEnvironmentDeploymentsApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) listEnvironmentDeploymentsApiRead(path string) (status int, body string) {
	this.createActiveUser(listEnvironmentDeploymentsApiReaderEmail, model.PermissionRead, listEnvironmentDeploymentsApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(listEnvironmentDeploymentsApiReaderEmail, listEnvironmentDeploymentsApiReaderPassword))

	return status, listEnvironmentDeploymentsApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestListEnvironmentDeploymentsApi_AnswersWhatThePageShowsToAReader() {
	this.listEnvironmentDeploymentsApiSeed()

	status, body := this.listEnvironmentDeploymentsApiRead("/api/list-environment-deployments?id=2")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "environment deployments listed",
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
  "deployments": [
    {
      "id": 2,
      "participant": "petstore_web",
      "currentParticipant": "petstore_web",
      "version": "1.0.0",
      "publicationId": 3,
      "rollback": false,
      "deployedAt": "<time>"
    },
    {
      "id": 1,
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "1.0.0",
      "publicationId": 1,
      "rollback": false,
      "deployedAt": "<time>"
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 2
}`, body)
}

func (this *IntegrationSuite) TestListEnvironmentDeploymentsApi_FiltersByName() {
	this.listEnvironmentDeploymentsApiSeed()

	status, body := this.listEnvironmentDeploymentsApiRead("/api/list-environment-deployments?id=2&name=api")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "environment deployments listed",
  "environment": {
    "id": 2,
    "name": "production",
    "running": 2,
    "lastDeployedAt": "<time>",
    "deployments": 2,
    "checks": 1
  },
  "blocked": 1,
  "name": "api",
  "deployments": [
    {
      "id": 1,
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "1.0.0",
      "publicationId": 1,
      "rollback": false,
      "deployedAt": "<time>"
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestListEnvironmentDeploymentsApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"":             "invalid id",
		"?id=x":        "invalid id",
		"?id=2&page=0": "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-environment-deployments" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListEnvironmentDeploymentsApi_UnknownEnvironmentOrPageIsNotFound() {
	this.listEnvironmentDeploymentsApiSeed()

	for query, message := range map[string]string{
		"?id=99":       "environment not found",
		"?id=2&page=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-environment-deployments" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListEnvironmentDeploymentsApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/list-environment-deployments?id=2", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
