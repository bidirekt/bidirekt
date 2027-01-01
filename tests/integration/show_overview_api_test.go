package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showOverviewApiReaderEmail    = "show-overview-api-reader@x.com"
	showOverviewApiReaderPassword = "show-overview-api-reader-correct-horse"
	showOverviewApiAPIv1          = `contract: bidirekt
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
	showOverviewApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	showOverviewApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var showOverviewApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showOverviewApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showOverviewApiSeed() {
	this.showOverviewApiPost("/api/environments", `{"environment":"staging"}`)
	this.showOverviewApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.showOverviewApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.showOverviewApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", showOverviewApiAPIv1}))
	this.showOverviewApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", showOverviewApiAPIv2}))
	this.showOverviewApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", showOverviewApiWeb}))
	this.showOverviewApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.showOverviewApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.showOverviewApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.showOverviewApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) showOverviewApiRead(path string) (status int, body string) {
	this.createActiveUser(showOverviewApiReaderEmail, model.PermissionRead, showOverviewApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(showOverviewApiReaderEmail, showOverviewApiReaderPassword))

	return status, showOverviewApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestShowOverviewApi_AnswersWhatThePageShowsToAReader() {
	this.showOverviewApiSeed()

	status, body := this.showOverviewApiRead("/api/show-overview")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "overview shown",
  "empty": false,
  "hasHistory": true,
  "numbers": {
    "participants": 3,
    "neverPublished": 1,
    "environments": 2,
    "versionsPublished": 3,
    "checksThisMonth": 2
  },
  "published": true,
  "stuck": 1,
  "blocked": [
    {
      "participant": "petstore_api",
      "version": "2.0.0",
      "environment": "production",
      "checkId": 1,
      "verdict": [{"name": "petstore_api"}, {"plain": " 2.0.0 cannot be deployed to "}, {"name": "production"}],
      "breaking": {
        "breaks": [
          "petstore_web"
        ],
        "needsDeployed": [],
        "text": [{"plain": "breaks "}, {"name": "petstore_web"}]
      }
    }
  ],
  "flow": [
    {
      "environment": {
        "id": 1,
        "name": "staging"
      },
      "running": 0,
      "blocked": 0,
      "ready": 1
    },
    {
      "environment": {
        "id": 2,
        "name": "production"
      },
      "running": 2,
      "blocked": 1,
      "ready": 0
    }
  ],
  "days": [
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 0,
      "blocked": 0,
      "deployments": 0
    },
    {
      "day": "<time>",
      "deployable": 1,
      "blocked": 1,
      "deployments": 2
    }
  ],
  "wouldBeBroken": 1
}`, body)
}

func (this *IntegrationSuite) TestShowOverviewApi_AnEmptyBrokerAnswersEmpty() {

	status, body := this.showOverviewApiRead("/api/show-overview")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"overview shown","empty":true,"hasHistory":false,"numbers":{"participants":0,"neverPublished":0,"environments":0,"versionsPublished":0,"checksThisMonth":0},"published":false,"stuck":0,"blocked":[],"flow":[],"days":[],"wouldBeBroken":0}`, body)
}

func (this *IntegrationSuite) TestShowOverviewApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-overview", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
