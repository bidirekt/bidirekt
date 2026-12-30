package integration_test

import (
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listParticipantPagesApiReaderEmail    = "list-participant-pages-api-reader@x.com"
	listParticipantPagesApiReaderPassword = "list-participant-pages-api-reader-correct-horse"
	listParticipantPagesApiAPIv1          = `contract: bidirekt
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
	listParticipantPagesApiAPIv2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	listParticipantPagesApiWeb = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`
)

var listParticipantPagesApiTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) listParticipantPagesApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) listParticipantPagesApiSeed() {
	this.listParticipantPagesApiPost("/api/environments", `{"environment":"staging"}`)
	this.listParticipantPagesApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.listParticipantPagesApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.listParticipantPagesApiPost("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"api.yaml", listParticipantPagesApiAPIv1}))
	this.listParticipantPagesApiPost("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"api.yaml", listParticipantPagesApiAPIv2}))
	this.listParticipantPagesApiPost("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", listParticipantPagesApiWeb}))
	this.listParticipantPagesApiPost("/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`)
	this.listParticipantPagesApiPost("/api/deployments", `{"participant":"petstore_web","version":"1.0.0","environment":"production"}`)
	this.listParticipantPagesApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	this.listParticipantPagesApiPost("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) listParticipantPagesApiRead(path string) (status int, body string) {
	this.createActiveUser(listParticipantPagesApiReaderEmail, model.PermissionRead, listParticipantPagesApiReaderPassword)
	status, _, body = this.getWithToken(path, this.signInToApi(listParticipantPagesApiReaderEmail, listParticipantPagesApiReaderPassword))

	return status, listParticipantPagesApiTimes.ReplaceAllString(body, `"<time>"`)
}

func (this *IntegrationSuite) TestListParticipantPagesApi_AnswersWhatThePageShowsToAReader() {
	this.listParticipantPagesApiSeed()

	status, body := this.listParticipantPagesApiRead("/api/list-participant-pages")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participants listed",
  "tab": "all",
  "counts": {
    "all": 3,
    "neverPublished": 1
  },
  "participants": [
    {
      "name": "petstore_admin",
      "decommissioned": false,
      "latestVersion": null,
      "publishedAt": null,
      "calls": 0,
      "calledBy": 0
    },
    {
      "name": "petstore_api",
      "decommissioned": false,
      "latestVersion": "2.0.0",
      "publishedAt": "<time>",
      "calls": 0,
      "calledBy": 1
    },
    {
      "name": "petstore_web",
      "decommissioned": false,
      "latestVersion": "1.0.0",
      "publishedAt": "<time>",
      "calls": 1,
      "calledBy": 0
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 3
}`, body)
}

func (this *IntegrationSuite) TestListParticipantPagesApi_NeverPublishedListsOnlyThoseWithoutAVersion() {
	this.listParticipantPagesApiSeed()

	status, body := this.listParticipantPagesApiRead("/api/list-participant-pages?tab=never-published")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "participants listed",
  "tab": "never-published",
  "counts": {
    "all": 3,
    "neverPublished": 1
  },
  "participants": [
    {
      "name": "petstore_admin",
      "decommissioned": false,
      "latestVersion": null,
      "publishedAt": null,
      "calls": 0,
      "calledBy": 0
    }
  ],
  "page": 1,
  "pageCount": 1,
  "total": 1
}`, body)
}

func (this *IntegrationSuite) TestListParticipantPagesApi_ParticipantsStillListsNamesOnly() {
	this.listParticipantPagesApiSeed()

	status, body := this.get("/api/participants")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"participants listed successfully","participants":["petstore_admin","petstore_api","petstore_web"]}`, body)
}

func (this *IntegrationSuite) TestListParticipantPagesApi_InvalidParametersAreBadRequest() {
	for query, message := range map[string]string{
		"?tab=nope": "invalid tab",
		"?page=0":   "invalid page",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-participant-pages" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListParticipantPagesApi_PagePastTheLastIsNotFound() {
	for query, message := range map[string]string{
		"?page=2": "page not found",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/list-participant-pages" + query)

			this.Equal(http.StatusNotFound, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestListParticipantPagesApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/list-participant-pages", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
