package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listActivityApiReaderEmail    = "list-activity-api-reader@x.com"
	listActivityApiReaderPassword = "list-activity-api-reader-correct-horse"
	listActivityApiAPIv1          = `contract: bidirekt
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
	listActivityApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	listActivityApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var listActivityApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) listActivityApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) listActivityApiSeed() {
	this.listActivityApiPost("/api/environments", `{"environment":"staging"}`)
	this.listActivityApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.listActivityApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.listActivityApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", listActivityApiAPIv1}))
	this.listActivityApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", listActivityApiAPIv2}))
	this.listActivityApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", listActivityApiWeb}))
	this.listActivityApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.listActivityApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.listActivityApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.listActivityApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) listActivityApiRead(path string) (status int, body string) {
	this.createActiveUser(listActivityApiReaderEmail, model.PermissionRead, listActivityApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(listActivityApiReaderEmail, listActivityApiReaderPassword))

	return status, listActivityApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestListActivityApi_AnswersWhatThePageShowsToAReader() {
	this.listActivityApiSeed()

	status, body := this.listActivityApiRead("/api/list-activity")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "activity listed",
  "type": "all",
  "types": ["all", "publications", "deployments", "checks", "blocked", "changes"],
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
  "events": [
    {
      "kind": "check",
      "id": 2,
      "at": "<time>",
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "2.0.0",
      "publicationId": 2,
      "environment": {
        "id": 1,
        "name": "staging"
      },
      "name": null,
      "newName": null,
      "deployable": true,
      "label": "Can deploy",
      "rolledBack": false,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "kind": "check",
      "id": 1,
      "at": "<time>",
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "2.0.0",
      "publicationId": 2,
      "environment": {
        "id": 2,
        "name": "production"
      },
      "name": null,
      "newName": null,
      "deployable": false,
      "label": "Blocked",
      "rolledBack": false,
      "breaking": {
        "breaks": [
          "petstore_web"
        ],
        "needsDeployed": [],
        "text": [{"plain": "breaks "}, {"name": "petstore_web"}]
      }
    },
    {
      "kind": "deployment",
      "id": 2,
      "at": "<time>",
      "participant": "petstore_web",
      "currentParticipant": "petstore_web",
      "version": "1.0.0",
      "publicationId": 3,
      "environment": {
        "id": 2,
        "name": "production"
      },
      "name": null,
      "newName": null,
      "deployable": false,
      "rolledBack": false,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "kind": "deployment",
      "id": 1,
      "at": "<time>",
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "1.0.0",
      "publicationId": 1,
      "environment": {
        "id": 2,
        "name": "production"
      },
      "name": null,
      "newName": null,
      "deployable": false,
      "rolledBack": false,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "kind": "publication",
      "id": 3,
      "at": "<time>",
      "participant": "petstore_web",
      "currentParticipant": "petstore_web",
      "version": "1.0.0",
      "publicationId": 3,
      "environment": null,
      "name": null,
      "newName": null,
      "deployable": false,
      "rolledBack": false,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "kind": "publication",
      "id": 2,
      "at": "<time>",
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "2.0.0",
      "publicationId": 2,
      "environment": null,
      "name": null,
      "newName": null,
      "deployable": false,
      "rolledBack": false,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    },
    {
      "kind": "publication",
      "id": 1,
      "at": "<time>",
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "1.0.0",
      "publicationId": 1,
      "environment": null,
      "name": null,
      "newName": null,
      "deployable": false,
      "rolledBack": false,
      "breaking": {
        "breaks": [],
        "needsDeployed": [],
        "text": []
      }
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 7
}`, body)
}

func (this *IntegrationSuite) TestListActivityApi_FiltersByTypeAndEnvironment() {
	this.listActivityApiSeed()

	status, body := this.listActivityApiRead("/api/list-activity?type=blocked&environment=2")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "activity listed",
  "type": "blocked",
  "types": ["all", "publications", "deployments", "checks", "blocked", "changes"],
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
    "id": 2,
    "name": "production"
  },
  "events": [
    {
      "kind": "check",
      "id": 1,
      "at": "<time>",
      "participant": "petstore_api",
      "currentParticipant": "petstore_api",
      "version": "2.0.0",
      "publicationId": 2,
      "environment": {
        "id": 2,
        "name": "production"
      },
      "name": null,
      "newName": null,
      "deployable": false,
      "label": "Blocked",
      "rolledBack": false,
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

func (this *IntegrationSuite) TestListActivityApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"?type=nope":     "invalid type",
		"?environment=x": "invalid environment",
		"?environment=0": "invalid environment",
		"?page=0":        "invalid page",
		"?page=x":        "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-activity" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListActivityApi_UnknownEnvironmentOrPageIsNotFound() {
	for query, message := range map[string]string{
		"?environment=99": "environment not found",
		"?page=2":         "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-activity" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListActivityApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/list-activity", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
