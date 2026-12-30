package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showParticipantVersionsApiReaderEmail    = "show-participant-versions-api-reader@x.com"
	showParticipantVersionsApiReaderPassword = "show-participant-versions-api-reader-correct-horse"
	showParticipantVersionsApiAPIv1          = `contract: bidirekt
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
	showParticipantVersionsApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	showParticipantVersionsApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var showParticipantVersionsApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showParticipantVersionsApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showParticipantVersionsApiSeed() {
	this.showParticipantVersionsApiPost("/api/environments", `{"environment":"staging"}`)
	this.showParticipantVersionsApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.showParticipantVersionsApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.showParticipantVersionsApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", showParticipantVersionsApiAPIv1}))
	this.showParticipantVersionsApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", showParticipantVersionsApiAPIv2}))
	this.showParticipantVersionsApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", showParticipantVersionsApiWeb}))
	this.showParticipantVersionsApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.showParticipantVersionsApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.showParticipantVersionsApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.showParticipantVersionsApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) showParticipantVersionsApiRead(path string) (status int, body string) {
	this.createActiveUser(showParticipantVersionsApiReaderEmail, model.PermissionRead, showParticipantVersionsApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(showParticipantVersionsApiReaderEmail, showParticipantVersionsApiReaderPassword))

	return status, showParticipantVersionsApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestShowParticipantVersionsApi_AnswersWhatThePageShowsToAReader() {
	this.showParticipantVersionsApiSeed()

	status, body := this.showParticipantVersionsApiRead("/api/show-participant-versions?name=petstore_api")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participant versions listed",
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
  "versions": [
    {
      "version": "2.0.0",
      "publishedAt": "<time>",
      "deployedIn": []
    },
    {
      "version": "1.0.0",
      "publishedAt": "<time>",
      "deployedIn": [
        {
          "id": 2,
          "name": "production"
        }
      ]
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 2
}`, body)
}

func (this *IntegrationSuite) TestShowParticipantVersionsApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"":                          "invalid name",
		"?name=Petstore":            "invalid name",
		"?name=petstore_api&page=0": "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-participant-versions" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowParticipantVersionsApi_UnknownParticipantOrPageIsNotFound() {
	this.showParticipantVersionsApiSeed()

	for query, message := range map[string]string{
		"?name=petstore_orders":     "participant not found",
		"?name=petstore_api&page=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-participant-versions" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowParticipantVersionsApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-participant-versions?name=petstore_api", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
