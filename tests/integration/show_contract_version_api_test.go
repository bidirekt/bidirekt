package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showContractVersionApiReaderEmail    = "show-contract-version-api-reader@x.com"
	showContractVersionApiReaderPassword = "show-contract-version-api-reader-correct-horse"
	showContractVersionApiAPIv1          = `contract: bidirekt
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
	showContractVersionApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	showContractVersionApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var showContractVersionApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showContractVersionApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showContractVersionApiSeed() {
	this.showContractVersionApiPost("/api/environments", `{"environment":"staging"}`)
	this.showContractVersionApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.showContractVersionApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.showContractVersionApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", showContractVersionApiAPIv1}))
	this.showContractVersionApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", showContractVersionApiAPIv2}))
	this.showContractVersionApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", showContractVersionApiWeb}))
	this.showContractVersionApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.showContractVersionApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.showContractVersionApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.showContractVersionApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) showContractVersionApiRead(path string) (status int, body string) {
	this.createActiveUser(showContractVersionApiReaderEmail, model.PermissionRead, showContractVersionApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(showContractVersionApiReaderEmail, showContractVersionApiReaderPassword))

	return status, showContractVersionApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestShowContractVersionApi_AnswersWhatThePageShowsToAReader() {
	this.showContractVersionApiSeed()

	status, body := this.showContractVersionApiRead("/api/show-contract-version?name=petstore_api&version=2.0.0")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "contract version shown",
  "participant": "petstore_api",
  "decommissioned": false,
  "version": "2.0.0",
  "publishedAt": "<time>",
  "newest": true,
  "files": [
    {
      "source": "api.yaml",
      "content": "contract: bidirekt\nprovides:\n  rest:\n    /pets:\n      get:\n        responses:\n          200: ~\n"
    }
  ],
  "states": [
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
      }
    }
  ]
}`, body)
}

func (this *IntegrationSuite) TestShowContractVersionApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"?version=2.0.0":               "invalid name",
		"?name=Petstore&version=2.0.0": "invalid name",
		"?name=petstore_api":           "invalid version",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-contract-version" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowContractVersionApi_UnknownVersionIsNotFound() {
	this.showContractVersionApiSeed()

	for query, message := range map[string]string{
		"?name=petstore_api&version=9.9.9":    "contract version not found",
		"?name=petstore_orders&version=2.0.0": "contract version not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-contract-version" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowContractVersionApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-contract-version?name=petstore_api&version=2.0.0", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
