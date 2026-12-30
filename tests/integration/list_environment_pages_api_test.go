package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listEnvironmentPagesApiReaderEmail    = "list-environment-pages-api-reader@x.com"
	listEnvironmentPagesApiReaderPassword = "list-environment-pages-api-reader-correct-horse"
	listEnvironmentPagesApiAPIv1          = `contract: bidirekt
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
	listEnvironmentPagesApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	listEnvironmentPagesApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var listEnvironmentPagesApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) listEnvironmentPagesApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) listEnvironmentPagesApiSeed() {
	this.listEnvironmentPagesApiPost("/api/environments", `{"environment":"staging"}`)
	this.listEnvironmentPagesApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.listEnvironmentPagesApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.listEnvironmentPagesApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", listEnvironmentPagesApiAPIv1}))
	this.listEnvironmentPagesApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", listEnvironmentPagesApiAPIv2}))
	this.listEnvironmentPagesApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", listEnvironmentPagesApiWeb}))
	this.listEnvironmentPagesApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.listEnvironmentPagesApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.listEnvironmentPagesApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.listEnvironmentPagesApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) listEnvironmentPagesApiRead(path string) (status int, body string) {
	this.createActiveUser(listEnvironmentPagesApiReaderEmail, model.PermissionRead, listEnvironmentPagesApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(listEnvironmentPagesApiReaderEmail, listEnvironmentPagesApiReaderPassword))

	return status, listEnvironmentPagesApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestListEnvironmentPagesApi_AnswersWhatThePageShowsToAReader() {
	this.listEnvironmentPagesApiSeed()

	status, body := this.listEnvironmentPagesApiRead("/api/list-environment-pages")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "environments listed",
  "environments": [
    {
      "id": 1,
      "name": "staging",
      "position": 1,
      "running": 0,
      "lastDeployment": null
    },
    {
      "id": 2,
      "name": "production",
      "position": 2,
      "running": 2,
      "lastDeployment": {
        "participant": "petstore_web",
        "currentParticipant": "petstore_web",
        "deployedAt": "<time>"
      }
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 2
}`, body)
}

func (this *IntegrationSuite) TestListEnvironmentPagesApi_EnvironmentsStillListsNamesOnly() {
	this.listEnvironmentPagesApiSeed()

	status, body := this.get("/api/environments")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environments listed successfully","environments":["staging","production"]}`, body)
}

func (this *IntegrationSuite) TestListEnvironmentPagesApi_InvalidPageIsBadRequest() {
	for query, message := range map[string]string{
		"?page=0": "invalid page",
		"?page=x": "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-environment-pages" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListEnvironmentPagesApi_PagePastTheLastIsNotFound() {
	for query, message := range map[string]string{
		"?page=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-environment-pages" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListEnvironmentPagesApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/list-environment-pages", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
