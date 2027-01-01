package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listEnvironmentChecksApiReaderEmail    = "list-environment-checks-api-reader@x.com"
	listEnvironmentChecksApiReaderPassword = "list-environment-checks-api-reader-correct-horse"
	listEnvironmentChecksApiAPIv1          = `contract: bidirekt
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
	listEnvironmentChecksApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	listEnvironmentChecksApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var listEnvironmentChecksApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) listEnvironmentChecksApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) listEnvironmentChecksApiSeed() {
	this.listEnvironmentChecksApiPost("/api/environments", `{"environment":"staging"}`)
	this.listEnvironmentChecksApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.listEnvironmentChecksApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.listEnvironmentChecksApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", listEnvironmentChecksApiAPIv1}))
	this.listEnvironmentChecksApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", listEnvironmentChecksApiAPIv2}))
	this.listEnvironmentChecksApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", listEnvironmentChecksApiWeb}))
	this.listEnvironmentChecksApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.listEnvironmentChecksApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.listEnvironmentChecksApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.listEnvironmentChecksApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) listEnvironmentChecksApiRead(path string) (status int, body string) {
	this.createActiveUser(listEnvironmentChecksApiReaderEmail, model.PermissionRead, listEnvironmentChecksApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(listEnvironmentChecksApiReaderEmail, listEnvironmentChecksApiReaderPassword))

	return status, listEnvironmentChecksApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestListEnvironmentChecksApi_AnswersWhatThePageShowsToAReader() {
	this.listEnvironmentChecksApiSeed()

	status, body := this.listEnvironmentChecksApiRead("/api/list-environment-checks?id=2")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "environment checks listed",
  "environment": {
    "id": 2,
    "name": "production",
    "running": 2,
    "lastDeployedAt": "<time>",
    "deployments": 2,
    "checks": 1
  },
  "blocked": 1,
  "tab": "all",
  "name": "",
  "checks": [
    {
      "id": 1,
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "2.0.0",
      "publicationId": 2,
      "deployable": false,
      "label": "Blocked",
      "createdAt": "<time>",
      "breaking": {
        "breaks": [
          "petstore_web"
        ],
        "needsDeployed": [],
        "text": [{"plain": "breaks "}, {"name": "petstore_web"}]
      }
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestListEnvironmentChecksApi_FiltersByTabAndName() {
	this.listEnvironmentChecksApiSeed()

	status, body := this.listEnvironmentChecksApiRead("/api/list-environment-checks?id=2&tab=blocked&name=api")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "environment checks listed",
  "environment": {
    "id": 2,
    "name": "production",
    "running": 2,
    "lastDeployedAt": "<time>",
    "deployments": 2,
    "checks": 1
  },
  "blocked": 1,
  "tab": "blocked",
  "name": "api",
  "checks": [
    {
      "id": 1,
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "2.0.0",
      "publicationId": 2,
      "deployable": false,
      "label": "Blocked",
      "createdAt": "<time>",
      "breaking": {
        "breaks": [
          "petstore_web"
        ],
        "needsDeployed": [],
        "text": [{"plain": "breaks "}, {"name": "petstore_web"}]
      }
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestListEnvironmentChecksApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"":               "invalid id",
		"?id=x":          "invalid id",
		"?id=2&tab=nope": "invalid tab",
		"?id=2&page=0":   "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-environment-checks" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListEnvironmentChecksApi_UnknownEnvironmentOrPageIsNotFound() {
	this.listEnvironmentChecksApiSeed()

	for query, message := range map[string]string{
		"?id=99":       "environment not found",
		"?id=2&page=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-environment-checks" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListEnvironmentChecksApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/list-environment-checks?id=2", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
