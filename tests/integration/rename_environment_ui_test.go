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
	renameEnvironmentUiPath           = "/environments/1/rename"
	renameEnvironmentUiConfirm        = renameEnvironmentUiPath + "/confirm"
	renameEnvironmentUiStepOne        = `<form class="sheet formcard confirm" method="post" action="` + renameEnvironmentUiConfirm + `">`
	renameEnvironmentUiStepTwo        = `<form class="sheet formcard confirm" method="post" action="` + renameEnvironmentUiPath + `">`
	renameEnvironmentUiButton         = `<a class="btn" href="` + renameEnvironmentUiPath + `">Rename</a>`
	renameEnvironmentUiReaderEmail    = "rename-environment-reader@x.com"
	renameEnvironmentUiReaderPassword = "rename-environment-reader-correct-horse"
	renameEnvironmentUiNoAccess       = "<h1>You don&#39;t have access</h1>"
	renameEnvironmentUiNotFound       = "<h1>Not Found</h1>"
	renameEnvironmentUiContract       = `contract: bidirekt
provides:
  rest:
    /pay:
      get:
        responses:
          200: ~
`
)

var (
	renameEnvironmentUiContent = regexp.MustCompile(`(?s)<div class="head">.*</main>`)
	renameEnvironmentUiTag     = regexp.MustCompile(`<[^>]*>`)
)

// renameEnvironmentUiTexts reads the title of the page and every line of text below it, as a person sees them.
func (this *IntegrationSuite) renameEnvironmentUiTexts(page string) []string {
	content := strings.ReplaceAll(renameEnvironmentUiContent.FindString(page), "</button>", "\n")
	this.Require().NotEmpty(content, page)

	var texts []string
	for line := range strings.Lines(content) {
		if text := strings.TrimSpace(html.UnescapeString(renameEnvironmentUiTag.ReplaceAllString(line, ""))); text != "" {
			texts = append(texts, text)
		}
	}

	return texts
}

func (this *IntegrationSuite) renameEnvironmentUiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equal(http.StatusOK, status, response)
}

func (this *IntegrationSuite) renameEnvironmentUiCreate(names ...string) {
	for _, name := range names {
		this.renameEnvironmentUiPost("/api/environments", `{"environment":"`+name+`"}`)
	}
}

func (this *IntegrationSuite) renameEnvironmentUiDeploy(participant string) {
	this.renameEnvironmentUiPost("/api/participants", `{"participant":"`+participant+`"}`)
	this.renameEnvironmentUiPost("/api/contracts", this.publishBody(participant, "1.0.0", contractFragment{"contract.yaml", renameEnvironmentUiContract}))
	this.renameEnvironmentUiPost("/api/deployments", `{"participant":"`+participant+`","version":"1.0.0","environment":"production"}`)
}

func (this *IntegrationSuite) renameEnvironmentUiSubmit(path, cookie, newName string) (status int, header http.Header, page string) {
	_, _, environments := this.getPage("/environments", cookie)

	return this.postForm(path, cookie, this.csrfTokenFrom(environments), url.Values{"name": {newName}})
}

func (this *IntegrationSuite) renameEnvironmentUiNames() []string {
	return repository.NewEnvironmentRepository(this.Components.Databases).ListNames(context.Background())
}

func (this *IntegrationSuite) TestRenameEnvironmentUi_OnlyTheSecondStepRenames() {
	this.renameEnvironmentUiCreate("production")
	cookie := this.signInAsAdmin()

	status, header, page := this.getPage(renameEnvironmentUiPath, cookie)
	this.Require().Equal(http.StatusOK, status, page)
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(page, renameEnvironmentUiStepOne)
	this.Contains(page, `<a href="/environments/1">production</a>`)
	this.NotContains(page, "aria-invalid")
	this.Equal([]string{"Rename production", "New name", "Shown exactly as written.", "Continue", "Cancel"}, this.renameEnvironmentUiTexts(page))

	status, _, page = this.renameEnvironmentUiSubmit(renameEnvironmentUiConfirm, cookie, "prod")
	this.Require().Equal(http.StatusOK, status, page)
	this.Contains(page, renameEnvironmentUiStepTwo)
	this.Contains(page, `<input type="hidden" name="name" value="prod">`)
	this.Contains(page, "<title>Rename production to prod? · Bidirekt</title>")
	this.Equal([]string{
		"Rename production to prod?",
		"Pipelines that use production get environment not found until they are updated.",
		"Its old deployments and checks keep the name production in the history.",
		"Rename",
		"Cancel",
	}, this.renameEnvironmentUiTexts(page))
	this.Equal([]string{"production"}, this.renameEnvironmentUiNames())
	this.Equal(0, this.countRows("registry_changes"))

	status, header, page = this.renameEnvironmentUiSubmit(renameEnvironmentUiPath, cookie, "prod")
	this.Require().Equal(http.StatusSeeOther, status, page)
	this.Equal("/environments/1", header.Get("Location"))
	this.Equal([]string{"prod"}, this.renameEnvironmentUiNames())
	_, _, page = this.getPage("/environments/1", cookie)
	this.Contains(page, `<span>environment renamed: prod</span>`)
	this.Contains(page, `<h1 class="name">prod</h1>`)
	_, _, page = this.getPage("/activity?type=changes", cookie)
	this.Contains(page, `<a class="badge env" href="/environments/1">production</a>`)
	this.Contains(page, `new name: <span class="name">prod</span>`)
}

func (this *IntegrationSuite) TestRenameEnvironmentUi_ARefusedNameGoesBackToTheFirstStepAtEitherStep() {
	this.renameEnvironmentUiCreate("production", "staging")
	cookie := this.signInAsAdmin()

	for _, path := range []string{renameEnvironmentUiConfirm, renameEnvironmentUiPath} {
		for _, refused := range []struct {
			newName string
			status  int
			message string
		}{
			{"", http.StatusBadRequest, "Environment invalid input"},
			{" prod", http.StatusBadRequest, "Environment invalid input"},
			{"production", http.StatusBadRequest, "New name is the current name"},
			{"staging", http.StatusConflict, "Environment already exists"},
		} {
			this.Run(path+" "+refused.newName, func() {
				status, _, page := this.renameEnvironmentUiSubmit(path, cookie, refused.newName)

				this.Equal(refused.status, status)
				this.Contains(page, renameEnvironmentUiStepOne)
				this.Contains(page, `value="`+refused.newName+`" required autofocus aria-invalid="true" aria-describedby="name-err">`)
				this.Equal([]string{"Rename production", "New name", refused.message, "Continue", "Cancel"}, this.renameEnvironmentUiTexts(page))
			})
		}
	}

	this.Equal([]string{"production", "staging"}, this.renameEnvironmentUiNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameEnvironmentUi_WhileParticipantsRunThereItListsThemAndHasNoForm() {
	this.renameEnvironmentUiCreate("production")
	this.renameEnvironmentUiDeploy("pay")
	this.renameEnvironmentUiDeploy("orders")
	cookie := this.signInAsAdmin()
	shown := func(status int, page string, expectedStatus int) {
		this.Equal(expectedStatus, status)
		this.NotContains(page, renameEnvironmentUiStepOne)
		this.NotContains(page, renameEnvironmentUiStepTwo)
		this.Contains(page, `<li><a class="name" href="/participants/pay">pay</a> <a class="ver" href="/participants/pay/versions/1.0.0">1.0.0</a> <a class="btn sm danger" href="/participants/pay/environments/1/decommission">Decommission</a></li>`)
		this.Equal([]string{
			"production can't be renamed",
			"These participants still run here. Decommission each of them here first:",
			"orders 1.0.0 Decommission",
			"pay 1.0.0 Decommission",
			"Back to production",
		}, this.renameEnvironmentUiTexts(page))
	}

	status, _, page := this.getPage(renameEnvironmentUiPath, cookie)
	shown(status, page, http.StatusOK)
	for _, path := range []string{renameEnvironmentUiConfirm, renameEnvironmentUiPath} {
		status, _, page = this.renameEnvironmentUiSubmit(path, cookie, "prod")
		shown(status, page, http.StatusConflict)
	}
	this.Equal([]string{"production"}, this.renameEnvironmentUiNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameEnvironmentUi_AnUnknownEnvironmentIsNotFoundAtEveryStep() {
	cookie := this.signInAsAdmin()

	for id, message := range map[string]string{
		"999999": "<h1>No environment with ID 999999</h1>",
		"01":     renameEnvironmentUiNotFound,
		"0":      renameEnvironmentUiNotFound,
		"abc":    renameEnvironmentUiNotFound,
	} {
		path := "/environments/" + id + "/rename"
		status, _, page := this.getPage(path, cookie)
		this.Equal(http.StatusNotFound, status, path)
		this.Contains(page, message, path)
		for _, submitted := range []string{path + "/confirm", path} {
			status, _, page = this.renameEnvironmentUiSubmit(submitted, cookie, "prod")
			this.Equal(http.StatusNotFound, status, submitted)
			this.Contains(page, message, submitted)
		}
	}
}

func (this *IntegrationSuite) TestRenameEnvironmentUi_OnlyTheAdminSeesTheButtonAndThePages() {
	this.renameEnvironmentUiCreate("production")
	this.createActiveUser(renameEnvironmentUiReaderEmail, model.PermissionRead, renameEnvironmentUiReaderPassword)
	tabs := []string{"/environments/1", "/environments/1/deployments", "/environments/1/checks"}

	for name, cookie := range map[string]string{
		"a writer": this.signInAsUser(suiteWriterEmail, suiteWriterPassword),
		"a reader": this.signInAsUser(renameEnvironmentUiReaderEmail, renameEnvironmentUiReaderPassword),
	} {
		this.Run(name, func() {
			for _, tab := range tabs {
				status, _, page := this.getPage(tab, cookie)
				this.Equal(http.StatusOK, status, tab)
				this.NotContains(page, "Rename", tab)
			}

			status, _, page := this.getPage(renameEnvironmentUiPath, cookie)
			this.Equal(http.StatusForbidden, status)
			this.Contains(page, renameEnvironmentUiNoAccess)
			for _, path := range []string{renameEnvironmentUiConfirm, renameEnvironmentUiPath} {
				status, _, page = this.renameEnvironmentUiSubmit(path, cookie, "prod")
				this.Equal(http.StatusForbidden, status, path)
				this.Contains(page, renameEnvironmentUiNoAccess, path)
			}
		})
	}

	admin := this.signInAsAdmin()
	for _, tab := range tabs {
		_, _, page := this.getPage(tab, admin)
		this.Contains(page, renameEnvironmentUiButton, tab)
	}
	this.Equal([]string{"production"}, this.renameEnvironmentUiNames())
}

func (this *IntegrationSuite) TestRenameEnvironmentUi_SignedOutIsRedirectedToSignIn() {
	this.renameEnvironmentUiCreate("production")

	status, header, _ := this.getPage(renameEnvironmentUiPath, "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fenvironments%2F1%2Frename", header.Get("Location"))
}
