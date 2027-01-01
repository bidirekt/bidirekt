package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listParticipantChecksApiReaderEmail    = "list-participant-checks-api-reader@x.com"
	listParticipantChecksApiReaderPassword = "list-participant-checks-api-reader-correct-horse"
	listParticipantChecksApiAPIv1          = `contract: bidirekt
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
	listParticipantChecksApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	listParticipantChecksApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var listParticipantChecksApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) listParticipantChecksApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) listParticipantChecksApiSeed() {
	this.listParticipantChecksApiPost("/api/environments", `{"environment":"staging"}`)
	this.listParticipantChecksApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.listParticipantChecksApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.listParticipantChecksApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", listParticipantChecksApiAPIv1}))
	this.listParticipantChecksApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", listParticipantChecksApiAPIv2}))
	this.listParticipantChecksApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", listParticipantChecksApiWeb}))
	this.listParticipantChecksApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.listParticipantChecksApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.listParticipantChecksApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.listParticipantChecksApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) listParticipantChecksApiRead(path string) (status int, body string) {
	this.createActiveUser(listParticipantChecksApiReaderEmail, model.PermissionRead, listParticipantChecksApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(listParticipantChecksApiReaderEmail, listParticipantChecksApiReaderPassword))

	return status, listParticipantChecksApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestListParticipantChecksApi_AnswersWhatThePageShowsToAReader() {
	this.listParticipantChecksApiSeed()

	status, body := this.listParticipantChecksApiRead("/api/list-participant-checks?name=petstore_api")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participant checks listed",
  "tab": "all",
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
  "checks": [
    {
      "id": 2,
      "version": "2.0.0",
      "publicationId": 2,
      "environment": {
        "id": 1,
        "name": "staging"
      },
      "deployable": true,
      "label": "Can deploy",
      "createdAt": "<time>",
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "id": 1,
      "version": "2.0.0",
      "publicationId": 2,
      "environment": {
        "id": 2,
        "name": "production"
      },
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
  "total": 2
}`, body)
}

func (this *IntegrationSuite) TestListParticipantChecksApi_BlockedListsOnlyBlockedChecks() {
	this.listParticipantChecksApiSeed()

	status, body := this.listParticipantChecksApiRead("/api/list-participant-checks?name=petstore_api&tab=blocked")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participant checks listed",
  "tab": "blocked",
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
  "checks": [
    {
      "id": 1,
      "version": "2.0.0",
      "publicationId": 2,
      "environment": {
        "id": 2,
        "name": "production"
      },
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

func (this *IntegrationSuite) TestListParticipantChecksApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"":                            "invalid name",
		"?name=petstore_api&tab=nope": "invalid tab",
		"?name=petstore_api&page=0":   "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-participant-checks" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListParticipantChecksApi_UnknownParticipantOrPageIsNotFound() {
	this.listParticipantChecksApiSeed()

	for query, message := range map[string]string{
		"?name=petstore_orders":     "participant not found",
		"?name=petstore_api&page=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-participant-checks" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListParticipantChecksApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/list-participant-checks?name=petstore_api", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
