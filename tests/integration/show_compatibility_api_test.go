package integration_test

import (
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showCompatibilityApiReaderEmail    = "show-compatibility-api-reader@x.com"
	showCompatibilityApiReaderPassword = "show-compatibility-api-reader-correct-horse"
	showCompatibilityApiAPIv1          = `contract: bidirekt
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
	showCompatibilityApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	showCompatibilityApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var showCompatibilityApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showCompatibilityApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showCompatibilityApiSeed() {
	this.showCompatibilityApiPost("/api/environments", `{"environment":"staging"}`)
	this.showCompatibilityApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.showCompatibilityApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.showCompatibilityApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", showCompatibilityApiAPIv1}))
	this.showCompatibilityApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", showCompatibilityApiAPIv2}))
	this.showCompatibilityApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", showCompatibilityApiWeb}))
	this.showCompatibilityApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.showCompatibilityApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.showCompatibilityApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.showCompatibilityApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) showCompatibilityApiRead(path string) (status int, body string) {
	this.createActiveUser(showCompatibilityApiReaderEmail, model.PermissionRead, showCompatibilityApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(showCompatibilityApiReaderEmail, showCompatibilityApiReaderPassword))

	return status, showCompatibilityApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestShowCompatibilityApi_AnswersWhatThePageShowsToAReader() {
	this.showCompatibilityApiSeed()

	status, body := this.showCompatibilityApiRead("/api/show-compatibility")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "compatibility shown",
  "tab": "attention",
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
  "columns": [
    {
      "id": 1,
      "name": "staging"
    },
    {
      "id": 2,
      "name": "production"
    }
  ],
  "counts": {
    "attention": 1,
    "blocked": 1,
    "ready": 1,
    "all": 2
  },
  "rows": [
    {
      "participant": "petstore_api",
      "version": "2.0.0",
      "cells": [
        {
          "environment": {
            "id": 1,
            "name": "staging"
          },
          "state": "ready",
          "label": "Can deploy",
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
          },
          "report": null
        },
        {
          "environment": {
            "id": 2,
            "name": "production"
          },
          "state": "blocked",
          "label": "Blocked",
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
          },
          "report": null
        }
      ]
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestShowCompatibilityApi_ADeployedVersionWhoseLatestCheckFailedSaysWhomItBreaks() {
	this.showCompatibilityApiSeed()
	this.showCompatibilityApiPost("/api/deployments", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)

	status, body := this.showCompatibilityApiRead("/api/show-compatibility?tab=all&environment=2&name=petstore_api")

	this.Equal(http.StatusOK, status)
	var shown struct {
		Rows []struct {
			Cells []struct {
				State       string `json:"state"`
				LatestCheck struct {
					Deployable bool `json:"deployable"`
				} `json:"latestCheck"`
				Breaking struct {
					Breaks        []string `json:"breaks"`
					NeedsDeployed []string `json:"needsDeployed"`
				} `json:"breaking"`
			} `json:"cells"`
		} `json:"rows"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &shown))
	this.Require().Len(shown.Rows, 1)
	cell := shown.Rows[0].Cells[0]
	this.Equal("up-to-date", cell.State)
	this.False(cell.LatestCheck.Deployable)
	this.Equal([]string{"petstore_web"}, cell.Breaking.Breaks)
	this.Empty(cell.Breaking.NeedsDeployed)
}

func (this *IntegrationSuite) TestShowCompatibilityApi_OpenCarriesTheReportsOfThatParticipant() {
	this.showCompatibilityApiSeed()

	status, body := this.showCompatibilityApiRead("/api/show-compatibility?open=petstore_api")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "compatibility shown",
  "tab": "attention",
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
  "columns": [
    {
      "id": 1,
      "name": "staging"
    },
    {
      "id": 2,
      "name": "production"
    }
  ],
  "counts": {
    "attention": 1,
    "blocked": 1,
    "ready": 1,
    "all": 2
  },
  "rows": [
    {
      "participant": "petstore_api",
      "version": "2.0.0",
      "cells": [
        {
          "environment": {
            "id": 1,
            "name": "staging"
          },
          "state": "ready",
          "label": "Can deploy",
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
          },
          "report": {
            "stored": true,
            "breaks": 0,
            "counterparts": []
          }
        },
        {
          "environment": {
            "id": 2,
            "name": "production"
          },
          "state": "blocked",
          "label": "Blocked",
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
          },
          "report": {
            "stored": true,
            "breaks": 1,
            "counterparts": [
              {
                "name": "petstore_web",
                "currentName": "petstore_web",
                "role": "consumer",
                "version": "1.0.0",
                "registered": true,
                "deployable": false,
                "label": "1 break",
                "breaks": 1
              }
            ]
          }
        }
      ]
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestShowCompatibilityApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"?tab=nope":      "invalid tab",
		"?environment=x": "invalid environment",
		"?page=0":        "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-compatibility" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowCompatibilityApi_UnknownEnvironmentOrPageIsNotFound() {
	for query, message := range map[string]string{
		"?environment=99": "environment not found",
		"?page=2":         "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-compatibility" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowCompatibilityApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-compatibility", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
