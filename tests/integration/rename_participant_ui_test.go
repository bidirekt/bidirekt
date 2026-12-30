package integration_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	renameParticipantUiPath     = "/participants/pay/rename"
	renameParticipantUiConfirm  = renameParticipantUiPath + "/confirm"
	renameParticipantUiStepOne  = `<form class="sheet formcard confirm" method="post" action="` + renameParticipantUiConfirm + `">`
	renameParticipantUiStepTwo  = `<form class="sheet formcard confirm" method="post" action="` + renameParticipantUiPath + `">`
	renameParticipantUiContract = `contract: bidirekt
provides:
  rest:
    /pay:
      get:
        responses:
          200: ~
`
)

var (
	renameParticipantUiContent = regexp.MustCompile(`(?s)<div class="head">.*</main>`)
	renameParticipantUiTag     = regexp.MustCompile(`<[^>]*>`)
)

// renameParticipantUiTexts reads the title of the page and every line of text below it, as a person sees them.
func (this *IntegrationSuite) renameParticipantUiTexts(page string) []string {
	content := strings.ReplaceAll(renameParticipantUiContent.FindString(page), "</button>", "\n")
	this.Require().NotEmpty(content, page)

	var texts []string
	for line := range strings.Lines(content) {
		if text := strings.TrimSpace(html.UnescapeString(renameParticipantUiTag.ReplaceAllString(line, ""))); text != "" {
			texts = append(texts, text)
		}
	}

	return texts
}

func (this *IntegrationSuite) createForRenameParticipantUi(names ...string) {
	for _, name := range names {
		status, body := this.post("/api/participants", `{"participant":"`+name+`"}`)
		this.Require().Equal(http.StatusOK, status, body)
	}
}

func (this *IntegrationSuite) publishForRenameParticipantUi() {
	status, body := this.post("/api/contracts", this.publishBody("pay", "1.0.0", contractFragment{"contract.yaml", renameParticipantUiContract}))
	this.Require().Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) submitRenameParticipantUi(path, cookie, newName string) (status int, header http.Header, page string) {
	_, _, participants := this.getPage("/participants", cookie)

	return this.postForm(path, cookie, this.csrfTokenFrom(participants), url.Values{"name": {newName}})
}

func (this *IntegrationSuite) TestRenameParticipantUi_OnlyTheSecondStepRenames() {
	this.createForRenameParticipantUi("pay")
	cookie := this.signInAsAdmin()

	status, _, page := this.getPage(renameParticipantUiPath, cookie)
	this.Require().Equal(http.StatusOK, status, page)
	this.Contains(page, renameParticipantUiStepOne)
	this.Equal([]string{
		"Rename pay",
		"New name",
		"Lowercase letters and digits, words joined by _ or -, at most 42 characters, like orders-api.",
		"Continue",
		"Cancel",
	}, this.renameParticipantUiTexts(page))

	status, _, page = this.submitRenameParticipantUi(renameParticipantUiConfirm, cookie, "payments")
	this.Require().Equal(http.StatusOK, status, page)
	this.Contains(page, renameParticipantUiStepTwo)
	this.Contains(page, `<input type="hidden" name="name" value="payments">`)
	this.Contains(page, "<title>Rename pay to payments? · Bidirekt</title>")
	this.Equal([]string{
		"Rename pay to payments?",
		"Pipelines that use pay get participant not found until they are updated.",
		"A consumer that already names pay in its contract must change to payments.",
		"Rename",
		"Cancel",
	}, this.renameParticipantUiTexts(page))
	status, _, _ = this.getPage("/participants/pay", cookie)
	this.Equal(http.StatusOK, status)
	this.Equal(0, this.countRows("registry_changes"))

	status, header, page := this.submitRenameParticipantUi(renameParticipantUiPath, cookie, "payments")
	this.Require().Equal(http.StatusSeeOther, status, page)
	this.Equal("/participants/payments", header.Get("Location"))
	status, _, page = this.getPage("/participants/payments", cookie)
	this.Equal(http.StatusOK, status)
	this.Contains(page, `<span>participant renamed: payments</span>`)
	status, _, _ = this.getPage("/participants/pay", cookie)
	this.Equal(http.StatusNotFound, status)
	_, _, page = this.getPage("/activity?type=changes", cookie)
	this.Contains(page, `<a class="name" href="/participants/payments">pay</a>`)
	this.Contains(page, `new name: <span class="name">payments</span>`)
}

func (this *IntegrationSuite) TestRenameParticipantUi_ARefusedNameGoesBackToTheFirstStepAtEitherStep() {
	this.createForRenameParticipantUi("pay", "orders")
	cookie := this.signInAsAdmin()

	for _, path := range []string{renameParticipantUiConfirm, renameParticipantUiPath} {
		for _, refused := range []struct {
			newName string
			status  int
			message string
		}{
			{"", http.StatusBadRequest, "Participant name must be lowercase letters and digits, words joined by _ or -"},
			{"Payments", http.StatusBadRequest, "Participant name must be lowercase letters and digits, words joined by _ or -"},
			{"pay", http.StatusBadRequest, "New name is the current name"},
			{"orders", http.StatusConflict, "Participant already exists"},
			{"new-participant", http.StatusConflict, `"new-participant" is reserved for the create participant page; pick another participant name`},
		} {
			this.Run(path+" "+refused.newName, func() {
				status, _, page := this.submitRenameParticipantUi(path, cookie, refused.newName)

				this.Equal(refused.status, status)
				this.Contains(page, renameParticipantUiStepOne)
				this.Contains(page, `value="`+refused.newName+`" required autofocus aria-invalid="true" aria-describedby="name-err">`)
				this.Equal([]string{"Rename pay", "New name", refused.message, "Continue", "Cancel"}, this.renameParticipantUiTexts(page))
			})
		}
	}

	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameParticipantUi_OneThatPublishedHasNoFormAndSaysTheWay() {
	this.createForRenameParticipantUi("pay")
	this.publishForRenameParticipantUi()
	cookie := this.signInAsAdmin()
	shown := func(status int, page string, expectedStatus int) {
		this.Equal(expectedStatus, status)
		this.NotContains(page, renameParticipantUiStepOne)
		this.NotContains(page, renameParticipantUiStepTwo)
		this.Equal([]string{
			"pay can't be renamed",
			"pay already published, and its consumers name it in their contracts.",
			"To change the name, create the new participant, move the consumers to it and delete pay.",
			"Back to pay",
		}, this.renameParticipantUiTexts(page))
	}

	status, _, page := this.getPage(renameParticipantUiPath, cookie)
	shown(status, page, http.StatusOK)
	for _, path := range []string{renameParticipantUiConfirm, renameParticipantUiPath} {
		status, _, page = this.submitRenameParticipantUi(path, cookie, "payments")
		shown(status, page, http.StatusConflict)
	}
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameParticipantUi_AnUnknownParticipantIsNotFoundAtEveryStep() {
	cookie := this.signInAsAdmin()

	status, _, page := this.getPage(renameParticipantUiPath, cookie)
	this.Equal(http.StatusNotFound, status)
	this.Contains(page, "No participant named pay")
	for _, path := range []string{renameParticipantUiConfirm, renameParticipantUiPath} {
		status, _, page = this.submitRenameParticipantUi(path, cookie, "payments")
		this.Equal(http.StatusNotFound, status)
		this.Contains(page, "No participant named pay")
	}
}
