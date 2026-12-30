package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listParticipantDeploymentsApiReaderEmail    = "list-participant-deployments-api-reader@x.com"
	listParticipantDeploymentsApiReaderPassword = "list-participant-deployments-api-reader-correct-horse"
	listParticipantDeploymentsApiAPIv1          = `contract: bidirekt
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
	listParticipantDeploymentsApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	listParticipantDeploymentsApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var listParticipantDeploymentsApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) listParticipantDeploymentsApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) listParticipantDeploymentsApiSeed() {
	this.listParticipantDeploymentsApiPost("/api/environments", `{"environment":"staging"}`)
	this.listParticipantDeploymentsApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.listParticipantDeploymentsApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.listParticipantDeploymentsApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", listParticipantDeploymentsApiAPIv1}))
	this.listParticipantDeploymentsApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", listParticipantDeploymentsApiAPIv2}))
	this.listParticipantDeploymentsApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", listParticipantDeploymentsApiWeb}))
	this.listParticipantDeploymentsApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.listParticipantDeploymentsApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.listParticipantDeploymentsApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.listParticipantDeploymentsApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) listParticipantDeploymentsApiRead(path string) (status int, body string) {
	this.createActiveUser(listParticipantDeploymentsApiReaderEmail, model.PermissionRead, listParticipantDeploymentsApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(listParticipantDeploymentsApiReaderEmail, listParticipantDeploymentsApiReaderPassword))

	return status, listParticipantDeploymentsApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestListParticipantDeploymentsApi_AnswersWhatThePageShowsToAReader() {
	this.listParticipantDeploymentsApiSeed()

	status, body := this.listParticipantDeploymentsApiRead("/api/list-participant-deployments?name=petstore_api")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participant deployments listed",
  "participant": {
    "name": "petstore_api",
    "decommissioned": false,
    "latestVersion": "2.0.0",
    "publishedAt": "<time>",
    "calls": 0,
    "calledBy": 1,
    "environments": 2,
    "versions": 2,
    "deployments": 1,
    "checks": 2
  },
  "environments": [
    {
      "id": 1,
      "name": "staging"
    },
    {
      "id": 2,
      "name": "production"
    }
  ],
  "environment": null,
  "deployments": [
    {
      "id": 1,
      "version": "1.0.0",
      "publicationId": 1,
      "environment": {
        "id": 2,
        "name": "production"
      },
      "rollback": false,
      "deployedAt": "<time>"
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestListParticipantDeploymentsApi_FiltersByEnvironment() {
	this.listParticipantDeploymentsApiSeed()

	status, body := this.listParticipantDeploymentsApiRead("/api/list-participant-deployments?name=petstore_api&environment=1")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participant deployments listed",
  "participant": {
    "name": "petstore_api",
    "decommissioned": false,
    "latestVersion": "2.0.0",
    "publishedAt": "<time>",
    "calls": 0,
    "calledBy": 1,
    "environments": 2,
    "versions": 2,
    "deployments": 1,
    "checks": 2
  },
  "environments": [
    {
      "id": 1,
      "name": "staging"
    },
    {
      "id": 2,
      "name": "production"
    }
  ],
  "environment": {
    "id": 1,
    "name": "staging"
  },
  "deployments": [],
  "page": 1,
  "pageCount": 1,
  "total": 0
}`, body)
}

func (this *IntegrationSuite) TestListParticipantDeploymentsApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"":                                 "invalid name",
		"?name=petstore_api&environment=x": "invalid environment",
		"?name=petstore_api&page=0":        "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-participant-deployments" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListParticipantDeploymentsApi_UnknownParticipantEnvironmentOrPageIsNotFound() {
	this.listParticipantDeploymentsApiSeed()

	for query, message := range map[string]string{
		"?name=petstore_orders":             "participant not found",
		"?name=petstore_api&environment=99": "environment not found",
		"?name=petstore_api&page=2":         "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-participant-deployments" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListParticipantDeploymentsApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/list-participant-deployments?name=petstore_api", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
