package integration_test

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const (
	deleteEnvironmentUiPath           = "/environments/1/delete"
	deleteEnvironmentUiForm           = `<form class="sheet formcard confirm" method="post" action="` + deleteEnvironmentUiPath + `">`
	deleteEnvironmentUiButton         = `<a class="btn danger" href="` + deleteEnvironmentUiPath + `">Delete environment</a>`
	deleteEnvironmentUiReaderEmail    = "delete-environment-reader@x.com"
	deleteEnvironmentUiReaderPassword = "delete-environment-reader-correct-horse"
	deleteEnvironmentUiNoAccess       = "<h1>You don&#39;t have access</h1>"
	deleteEnvironmentUiNotFound       = "<h1>Not Found</h1>"
	deleteEnvironmentUiContract       = `contract: bidirekt
provides:
  rest:
    /pay:
      get:
        responses:
          200: ~
`
)

var (
	deleteEnvironmentUiContent = regexp.MustCompile(`(?s)<div class="head">.*</main>`)
	deleteEnvironmentUiTag     = regexp.MustCompile(`<[^>]*>`)
)

// deleteEnvironmentUiTexts reads the title of the page and every line of text below it, as a person sees them.
func (this *IntegrationSuite) deleteEnvironmentUiTexts(page string) []string {
	content := strings.ReplaceAll(deleteEnvironmentUiContent.FindString(page), "</button>", "\n")
	this.Require().NotEmpty(content, page)

	var texts []string
	for line := range strings.Lines(content) {
		if text := strings.TrimSpace(html.UnescapeString(deleteEnvironmentUiTag.ReplaceAllString(line, ""))); text != "" {
			texts = append(texts, text)
		}
	}

	return texts
}

func (this *IntegrationSuite) deleteEnvironmentUiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equal(http.StatusOK, status, response)
}

func (this *IntegrationSuite) deleteEnvironmentUiCreate(names ...string) {
	for _, name := range names {
		this.deleteEnvironmentUiPost("/api/environments", `{"environment":"`+name+`"}`)
	}
}

func (this *IntegrationSuite) deleteEnvironmentUiDeploy(participant string) {
	this.deleteEnvironmentUiPost("/api/participants", `{"participant":"`+participant+`"}`)
	this.deleteEnvironmentUiPost("/api/contracts", this.publishBody(participant, "1.0.0", contractFragment{"contract.yaml", deleteEnvironmentUiContract}))
	this.deleteEnvironmentUiPost("/api/deployments", `{"participant":"`+participant+`","version":"1.0.0","environment":"production"}`)
}

func (this *IntegrationSuite) deleteEnvironmentUiSubmit(path, cookie, typedName string) (status int, header http.Header, page string) {
	_, _, environments := this.getPage("/environments", cookie)

	return this.postForm(path, cookie, this.csrfTokenFrom(environments), url.Values{"name": {typedName}})
}

func (this *IntegrationSuite) deleteEnvironmentUiNames() []string {
	return repository.NewEnvironmentRepository(this.Components.Databases).ListNames(context.Background())
}

func (this *IntegrationSuite) TestDeleteEnvironmentUi_ThePageSaysWhatStaysAndTheTypedNameDeletes() {
	this.deleteEnvironmentUiCreate("production", "staging")
	this.deleteEnvironmentUiDeploy("pay")
	this.deleteEnvironmentUiPost("/api/can-i-deploy", `{"participant":"pay","version":"1.0.0","environment":"production"}`)
	this.deleteEnvironmentUiPost("/api/can-i-deploy", `{"participant":"pay","version":"1.0.0","environment":"production"}`)
	status, _, body := this.postWithToken("/api/decommission-participant", this.signInToApi(suiteAdminEmail, suiteAdminSecret), `{"participant":"pay","environmentId":1}`)
	this.Require().Equal(http.StatusOK, status, body)
	cookie := this.signInAsAdmin()

	status, header, page := this.getPage(deleteEnvironmentUiPath, cookie)
	this.Require().Equal(http.StatusOK, status, page)
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(page, "<title>Delete production? · Bidirekt</title>")
	this.Contains(page, deleteEnvironmentUiForm)
	this.Contains(page, `<a href="/environments/1">production</a>`)
	this.Contains(page, `<input class="input" id="name" name="name" type="text" autocomplete="off" value="" required>`)
	this.Equal([]string{
		"Delete production?",
		"Nothing runs in production. Deleting it frees the name. Its 1 deployment and 2 checks stay in the history.",
		"Pipelines that use production get environment not found.",
		"This can't be undone.",
		"Type production to confirm",
		"Delete environment",
		"Cancel",
	}, this.deleteEnvironmentUiTexts(page))
	this.Equal([]string{"production", "staging"}, this.deleteEnvironmentUiNames())

	status, header, page = this.deleteEnvironmentUiSubmit(deleteEnvironmentUiPath, cookie, "production")
	this.Require().Equal(http.StatusSeeOther, status, page)
	this.Equal("/environments", header.Get("Location"))
	this.Equal([]string{"staging"}, this.deleteEnvironmentUiNames())
	_, _, page = this.getPage("/environments", cookie)
	this.Contains(page, `<span>environment deleted: production</span>`)
	status, _, _ = this.getPage("/environments/1", cookie)
	this.Equal(http.StatusNotFound, status)
	_, _, page = this.getPage("/activity?type=changes", cookie)
	this.Contains(page, `Environment deleted</span>`)
	this.Contains(page, `<span class="badge env">production</span>`)
	this.NotContains(page, `href="/environments/1"`)
}

func (this *IntegrationSuite) TestDeleteEnvironmentUi_AnotherTypedNameDeletesNothing() {
	this.deleteEnvironmentUiCreate("production")
	cookie := this.signInAsAdmin()

	for _, typedName := range []string{"", "Production", "production ", "staging"} {
		this.Run(typedName, func() {
			status, _, page := this.deleteEnvironmentUiSubmit(deleteEnvironmentUiPath, cookie, typedName)

			this.Equal(http.StatusBadRequest, status)
			this.Contains(page, deleteEnvironmentUiForm)
			this.Contains(page, `value="`+typedName+`" required autofocus aria-invalid="true" aria-describedby="name-err">`)
			this.Contains(this.deleteEnvironmentUiTexts(page), "Type production to confirm")
			this.Contains(page, `<span>Type production to confirm</span>`)
		})
	}

	this.Equal([]string{"production"}, this.deleteEnvironmentUiNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestDeleteEnvironmentUi_WhileParticipantsRunThereItListsThemAndHasNoForm() {
	this.deleteEnvironmentUiCreate("production")
	this.deleteEnvironmentUiDeploy("pay")
	this.deleteEnvironmentUiDeploy("orders")
	cookie := this.signInAsAdmin()
	shown := func(status int, page string, expectedStatus int) {
		this.Equal(expectedStatus, status)
		this.NotContains(page, deleteEnvironmentUiForm)
		this.Contains(page, `<li><a class="name" href="/participants/pay">pay</a> <a class="ver" href="/participants/pay/versions/1.0.0">1.0.0</a> <a class="btn sm danger" href="/participants/pay/environments/1/decommission">Decommission</a></li>`)
		this.Equal([]string{
			"production can't be deleted",
			"These participants still run here. Decommission each of them here first:",
			"orders 1.0.0 Decommission",
			"pay 1.0.0 Decommission",
			"Back to production",
		}, this.deleteEnvironmentUiTexts(page))
	}

	status, _, page := this.getPage(deleteEnvironmentUiPath, cookie)
	shown(status, page, http.StatusOK)
	for _, typedName := range []string{"production", "staging"} {
		status, _, page = this.deleteEnvironmentUiSubmit(deleteEnvironmentUiPath, cookie, typedName)
		shown(status, page, http.StatusConflict)
	}
	this.Equal([]string{"production"}, this.deleteEnvironmentUiNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestDeleteEnvironmentUi_AnUnknownEnvironmentIsNotFound() {
	cookie := this.signInAsAdmin()

	for id, message := range map[string]string{
		"999999": "<h1>No environment with ID 999999</h1>",
		"01":     deleteEnvironmentUiNotFound,
		"0":      deleteEnvironmentUiNotFound,
		"abc":    deleteEnvironmentUiNotFound,
	} {
		path := "/environments/" + id + "/delete"
		status, _, page := this.getPage(path, cookie)
		this.Equal(http.StatusNotFound, status, path)
		this.Contains(page, message, path)
		status, _, page = this.deleteEnvironmentUiSubmit(path, cookie, "production")
		this.Equal(http.StatusNotFound, status, path)
		this.Contains(page, message, path)
	}
}

func (this *IntegrationSuite) TestDeleteEnvironmentUi_OnlyTheAdminSeesTheButtonAndThePage() {
	this.deleteEnvironmentUiCreate("production")
	this.createActiveUser(deleteEnvironmentUiReaderEmail, model.PermissionRead, deleteEnvironmentUiReaderPassword)
	tabs := []string{"/environments/1", "/environments/1/deployments", "/environments/1/checks"}

	for name, cookie := range map[string]string{
		"a writer": this.signInAsUser(suiteWriterEmail, suiteWriterPassword),
		"a reader": this.signInAsUser(deleteEnvironmentUiReaderEmail, deleteEnvironmentUiReaderPassword),
	} {
		this.Run(name, func() {
			for _, tab := range tabs {
				status, _, page := this.getPage(tab, cookie)
				this.Equal(http.StatusOK, status, tab)
				this.NotContains(page, "Delete environment", tab)
			}

			status, _, page := this.getPage(deleteEnvironmentUiPath, cookie)
			this.Equal(http.StatusForbidden, status)
			this.Contains(page, deleteEnvironmentUiNoAccess)
			status, _, page = this.deleteEnvironmentUiSubmit(deleteEnvironmentUiPath, cookie, "production")
			this.Equal(http.StatusForbidden, status)
			this.Contains(page, deleteEnvironmentUiNoAccess)
		})
	}

	admin := this.signInAsAdmin()
	for _, tab := range tabs {
		_, _, page := this.getPage(tab, admin)
		this.Contains(page, deleteEnvironmentUiButton, tab)
	}
	this.Equal([]string{"production"}, this.deleteEnvironmentUiNames())
}
