package integration_test

import (
	"context"
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showPublicationReaderEmail    = "show-publication-reader@x.com"
	showPublicationReaderPassword = "show-publication-reader-correct-horse"
	showPublicationContract       = `contract: bidirekt
provides:
  rest:
    /pets: # <kept>
      get:
        responses:
          200: ~
`
)

var showPublicationTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) showPublicationPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showPublicationSeed() {
	this.showPublicationPost("/api/participants", `{"participant":"pay"}`)
	this.showPublicationPost("/api/contracts", this.publishBody("pay", "1.4.0", contractFragment{"api.yaml", showPublicationContract}))
}

func (this *IntegrationSuite) showPublicationDeleteParticipant() {
	status, _, body := this.postWithToken("/api/delete-participant", this.signInToApi(suiteAdminEmail, suiteAdminSecret), `{"participant":"pay"}`)
	this.Require().Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) showPublicationJSON(currentParticipant string) string {
	return `{
  "message": "publication shown",
  "id": 1,
  "participant": "pay",
  "currentParticipant": ` + currentParticipant + `,
  "version": "1.4.0",
  "publishedAt": "<time>",
  "files": [
    {
      "source": "api.yaml",
      "content": "contract: bidirekt\nprovides:\n  rest:\n    /pets: # <kept>\n      get:\n        responses:\n          200: ~\n"
    }
  ]
}`
}

func (this *IntegrationSuite) TestShowPublicationApi_AnswersThePublicationToAReaderAlsoAfterTheDeletion() {
	this.showPublicationSeed()
	this.createActiveUser(showPublicationReaderEmail, model.PermissionRead, showPublicationReaderPassword)
	token := this.signInToApi(showPublicationReaderEmail, showPublicationReaderPassword)

	status, _, body := this.getWithToken("/api/show-publication?id=1", token)
	this.Equal(http.StatusOK, status)
	this.JSONEq(this.showPublicationJSON(`"pay"`), showPublicationTimes.ReplaceAllString(body, `"<time>"`))

	this.showPublicationDeleteParticipant()

	status, _, body = this.getWithToken("/api/show-publication?id=1", token)
	this.Equal(http.StatusOK, status)
	this.JSONEq(this.showPublicationJSON(`null`), showPublicationTimes.ReplaceAllString(body, `"<time>"`))
}

func (this *IntegrationSuite) TestShowPublicationApi_InvalidIDIsBadRequestAndUnknownIsNotFound() {
	for path, expected := range map[string]struct {
		status  int
		message string
	}{
		"/api/show-publication":        {http.StatusBadRequest, "invalid id"},
		"/api/show-publication?id=abc": {http.StatusBadRequest, "invalid id"},
		"/api/show-publication?id=0":   {http.StatusBadRequest, "invalid id"},
		"/api/show-publication?id=999": {http.StatusNotFound, "publication not found"},
	} {
		this.Run(path, func() {
			status, body := this.get(path)

			this.Equal(expected.status, status)
			this.JSONEq(`{"message":"`+expected.message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowPublicationApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-publication?id=1", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}

func (this *IntegrationSuite) TestShowPublicationUi_LinksToTheParticipantAndItsVersionWhileItExists() {
	this.showPublicationSeed()
	_, err := this.Pool.Exec(context.Background(), `UPDATE participants SET name = 'payments'`)
	this.Require().NoError(err)
	this.createActiveUser(showPublicationReaderEmail, model.PermissionRead, showPublicationReaderPassword)

	status, _, page := this.getPage("/publications/1", this.signInAsUser(showPublicationReaderEmail, showPublicationReaderPassword))

	this.Equal(http.StatusOK, status)
	this.Contains(page, `<span class="name">pay</span> <span class="ver">1.4.0</span>`)
	this.Contains(page, `<a href="/participants/payments">pay</a>`)
	this.Contains(page, `<a href="/participants/payments/versions/1.4.0">1.4.0</a>`)
	this.Regexp(`Published <time class="time" datetime="`, page)
	this.Contains(page, `<span class="path">api.yaml</span>`)
	this.Contains(page, `<span class="l">    /pets: # &lt;kept&gt;
</span>`)
	this.NotContains(page, "was deleted")
}

func (this *IntegrationSuite) TestShowPublicationUi_SaysTheParticipantWasDeletedAndHasNoLinkToIt() {
	this.showPublicationSeed()
	this.showPublicationDeleteParticipant()
	this.showPublicationPost("/api/participants", `{"participant":"pay"}`)

	status, _, page := this.getPage("/publications/1", this.signInAsAdmin())

	this.Equal(http.StatusOK, status)
	this.Contains(page, `<span class="name">pay</span> was deleted`)
	this.Contains(page, `<span class="l">    /pets: # &lt;kept&gt;
</span>`)
	this.NotContains(page, "/participants/pay")
}

func (this *IntegrationSuite) TestShowPublicationUi_UnknownIDIsANotFoundPage() {
	cookie := this.signInAsAdmin()
	for _, path := range []string{"/publications/999", "/publications/0", "/publications/abc"} {
		status, header, _ := this.getPage(path, cookie)

		this.Equal(http.StatusNotFound, status, path)
		this.Contains(header.Get("Content-Type"), "text/html", path)
	}
	_, _, missing := this.getPage("/publications/999", cookie)
	this.Contains(missing, "No publication with ID 999")
}
