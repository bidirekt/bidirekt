package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showParticipantOverviewApiReaderEmail    = "show-participant-overview-api-reader@x.com"
	showParticipantOverviewApiReaderPassword = "show-participant-overview-api-reader-correct-horse"
	showParticipantOverviewApiAPIv1          = `contract: bidirekt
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
	showParticipantOverviewApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	showParticipantOverviewApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var showParticipantOverviewApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showParticipantOverviewApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showParticipantOverviewApiSeed() {
	this.showParticipantOverviewApiPost("/api/environments", `{"environment":"staging"}`)
	this.showParticipantOverviewApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.showParticipantOverviewApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.showParticipantOverviewApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", showParticipantOverviewApiAPIv1}))
	this.showParticipantOverviewApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", showParticipantOverviewApiAPIv2}))
	this.showParticipantOverviewApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", showParticipantOverviewApiWeb}))
	this.showParticipantOverviewApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.showParticipantOverviewApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.showParticipantOverviewApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.showParticipantOverviewApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) showParticipantOverviewApiRead(path string) (status int, body string) {
	this.createActiveUser(showParticipantOverviewApiReaderEmail, model.PermissionRead, showParticipantOverviewApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(showParticipantOverviewApiReaderEmail, showParticipantOverviewApiReaderPassword))

	return status, showParticipantOverviewApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestShowParticipantOverviewApi_AnswersWhatThePageShowsToAReader() {
	this.showParticipantOverviewApiSeed()

	status, body := this.showParticipantOverviewApiRead("/api/show-participant-overview?name=petstore_api")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participant overview shown",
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
  "states": [
    {
      "environment": {
        "id": 1,
        "name": "staging"
      },
      "state": "ready",
      "label": "Can deploy",
      "canDecommission": false,
      "runningVersion": "",
      "deployedAt": null,
      "latestCheck": {
        "id": 2,
        "deployable": true,
        "createdAt": "<time>"
      },
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "environment": {
        "id": 2,
        "name": "production"
      },
      "state": "blocked",
      "label": "Blocked",
      "canDecommission": true,
      "runningVersion": "1.0.0",
      "deployedAt": null,
      "latestCheck": {
        "id": 1,
        "deployable": false,
        "createdAt": "<time>"
      },
      "breaking": {
        "breaks": [
          "petstore_web"
        ],
        "needsDeployed": [],
        "text": [{"plain": "breaks "}, {"name": "petstore_web"}]
      }
    }
  ],
  "decommissions": [],
  "links": [],
  "calls": [],
  "callsPage": 1,
  "callsPageCount": 1,
  "callsTotal": 0,
  "calledBy": [
    "petstore_web"
  ],
  "calledByPage": 1,
  "calledByPageCount": 1,
  "calledByTotal": 1
}`, body)
}

func (this *IntegrationSuite) TestShowParticipantOverviewApi_ListsTheProvidersItCalls() {
	this.showParticipantOverviewApiSeed()

	status, body := this.showParticipantOverviewApiRead("/api/show-participant-overview?name=petstore_web")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participant overview shown",
  "participant": {
    "name": "petstore_web",
    "decommissioned": false,
    "latestVersion": "1.0.0",
    "publishedAt": "<time>",
    "calls": 1,
    "calledBy": 0,
    "environments": 2,
    "versions": 1,
    "deployments": 1,
    "checks": 0
  },
  "states": [
    {
      "environment": {
        "id": 1,
        "name": "staging"
      },
      "state": "not-asked",
      "label": "Not checked yet",
      "canDecommission": false,
      "runningVersion": "",
      "deployedAt": null,
      "latestCheck": null,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "environment": {
        "id": 2,
        "name": "production"
      },
      "state": "up-to-date",
      "label": "Deployed",
      "canDecommission": true,
      "runningVersion": "1.0.0",
      "deployedAt": "<time>",
      "latestCheck": null,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    }
  ],
  "decommissions": [],
  "links": [],
  "calls": [
    {
      "name": "petstore_api",
      "registered": true
    }
  ],
  "callsPage": 1,
  "callsPageCount": 1,
  "callsTotal": 1,
  "calledBy": [],
  "calledByPage": 1,
  "calledByPageCount": 1,
  "calledByTotal": 0
}`, body)
}

func (this *IntegrationSuite) TestShowParticipantOverviewApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"":                                  "invalid name",
		"?name=Petstore":                    "invalid name",
		"?name=petstore_api&callsPage=0":    "invalid callsPage",
		"?name=petstore_api&calledByPage=x": "invalid calledByPage",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-participant-overview" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowParticipantOverviewApi_UnknownParticipantOrPageIsNotFound() {
	this.showParticipantOverviewApiSeed()

	for query, message := range map[string]string{
		"?name=petstore_orders":             "participant not found",
		"?name=petstore_api&callsPage=2":    "page not found",
		"?name=petstore_api&calledByPage=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-participant-overview" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowParticipantOverviewApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-participant-overview?name=petstore_api", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
