package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showCheckApiReaderEmail    = "show-check-api-reader@x.com"
	showCheckApiReaderPassword = "show-check-api-reader-correct-horse"
	showCheckApiAPIv1          = `contract: bidirekt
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
	showCheckApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	showCheckApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var showCheckApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showCheckApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showCheckApiSeed() {
	this.showCheckApiPost("/api/environments", `{"environment":"staging"}`)
	this.showCheckApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.showCheckApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.showCheckApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", showCheckApiAPIv1}))
	this.showCheckApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", showCheckApiAPIv2}))
	this.showCheckApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", showCheckApiWeb}))
	this.showCheckApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.showCheckApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.showCheckApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.showCheckApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) showCheckApiRead(path string) (status int, body string) {
	this.createActiveUser(showCheckApiReaderEmail, model.PermissionRead, showCheckApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(showCheckApiReaderEmail, showCheckApiReaderPassword))

	return status, showCheckApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestShowCheckApi_AnswersABlockedCheckWithItsReport() {
	this.showCheckApiSeed()

	status, body := this.showCheckApiRead("/api/show-check?id=1")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "check shown",
  "check": {
    "id": 1,
    "participant": "petstore_api",
    "currentParticipant": "petstore_api",
    "version": "2.0.0",
    "publicationId": 2,
    "environment": {
      "id": 2,
      "name": "production"
    },
    "deployable": false,
    "label": "Blocked",
    "createdAt": "<time>"
  },
  "verdict": [{"name": "petstore_api"}, {"plain": " 2.0.0 cannot be deployed to "}, {"name": "production"}],
  "compared": [],
  "report": {
    "stored": true,
    "notStored": [],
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
  },
  "results": {
    "petstore_web": {
      "deployable": false,
      "participantVersion": "1.0.0",
      "header": [{"name": "petstore_web"}, {"plain": " (1.0.0, deployed)"}],
      "resources": [
        {
          "resource": {"protocol": "rest", "method": "GET", "path": "/pets/*"},
          "title": [{"code": "GET /pets/*"}],
          "lines": [
            {
              "text": [{"name": "petstore_api"}, {"plain": " removed "}, {"code": "GET /pets/*"}, {"plain": ", but "}, {"name": "petstore_web"}, {"plain": " still calls it"}],
              "causes": [],
              "fixes": [
                {"participant": "petstore_api", "beingDeployed": true, "action": "keep it until petstore_web stops calling it"},
                {"participant": "petstore_web", "beingDeployed": false, "action": "stop calling it"}
              ],
              "graph": null,
              "breaks": [{"reason": "provider_resource_removed_but_still_consumed", "role": "provider"}]
            }
          ],
          "interactions": []
        }
      ],
      "fields": []
    }
  }
}`, body)
}

func (this *IntegrationSuite) TestShowCheckApi_AnswersADeployableCheck() {
	this.showCheckApiSeed()

	status, body := this.showCheckApiRead("/api/show-check?id=2")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "check shown",
  "check": {
    "id": 2,
    "participant": "petstore_api",
    "currentParticipant": "petstore_api",
    "version": "2.0.0",
    "publicationId": 2,
    "environment": {
      "id": 1,
      "name": "staging"
    },
    "deployable": true,
    "label": "Can deploy",
    "createdAt": "<time>"
  },
  "verdict": [{"name": "petstore_api"}, {"plain": " 2.0.0 can be deployed to "}, {"name": "staging"}],
  "compared": [{"plain": "nothing deployed in "}, {"name": "staging"}, {"plain": " to compare with"}],
  "report": {
    "stored": true,
    "notStored": [],
    "breaks": 0,
    "counterparts": []
  },
  "results": {}
}`, body)
}

func (this *IntegrationSuite) TestShowCheckApi_InvalidIDIsBadRequest() {
	for query, message := range map[string]string{
		"":       "invalid id",
		"?id=x":  "invalid id",
		"?id=0":  "invalid id",
		"?id=01": "invalid id",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-check" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowCheckApi_UnknownCheckIsNotFound() {
	for query, message := range map[string]string{
		"?id=99": "check not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-check" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowCheckApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-check?id=1", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
