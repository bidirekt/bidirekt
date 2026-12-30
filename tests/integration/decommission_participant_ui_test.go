package integration_test

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	decommissionUiPath           = "/participants/petstore_api/environments/1/decommission"
	decommissionUiReactivatePath = "/participants/petstore_api/decommissions/1/reactivate"
	decommissionUiMark           = `<span class="badge quiet">Decommissioned</span>`

	decommissionUiAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	decommissionUiWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
`
)

var (
	decommissionUiContent = regexp.MustCompile(`(?s)<div class="head">.*</main>`)
	decommissionUiTag     = regexp.MustCompile(`<[^>]*>`)
	decommissionUiActions = regexp.MustCompile(`<td class="acts">(.*)</td>`)
)

// decommissionUiTexts reads the title of the page and every line of text below it, as a person sees them.
func (this *IntegrationSuite) decommissionUiTexts(page string) []string {
	content := strings.ReplaceAll(decommissionUiContent.FindString(page), "</button>", "\n")
	this.Require().NotEmpty(content, page)

	var texts []string
	for line := range strings.Lines(content) {
		if text := strings.TrimSpace(html.UnescapeString(decommissionUiTag.ReplaceAllString(line, ""))); text != "" {
			texts = append(texts, text)
		}
	}

	return texts
}

func decommissionUiActionsOf(page string) []string {
	var actions []string
	for _, match := range decommissionUiActions.FindAllStringSubmatch(page, -1) {
		actions = append(actions, match[1])
	}

	return actions
}

func (this *IntegrationSuite) mustPostForDecommissionUi(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) deployForDecommissionUi(participant, environment string) {
	this.mustPostForDecommissionUi("/api/deployments", `{"participant":"`+participant+`","version":"1.0.0","environment":"`+environment+`"}`)
}

// setUpDecommissionUi registers staging (1) and production (2), and petstore_api and its consumer petstore_web, running
// nowhere.
func (this *IntegrationSuite) setUpDecommissionUi() {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForDecommissionUi("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for participant, contract := range map[string]string{"petstore_api": decommissionUiAPIContract, "petstore_web": decommissionUiWebContract} {
		this.mustPostForDecommissionUi("/api/participants", `{"participant":"`+participant+`"}`)
		this.mustPostForDecommissionUi("/api/contracts", this.publishBody(participant, "1.0.0", contractFragment{"contract.yaml", contract}))
	}
}

func (this *IntegrationSuite) pageForDecommissionUi(path, cookie string) string {
	status, _, page := this.getPage(path, cookie)
	this.Require().Equal(http.StatusOK, status, page)

	return page
}

func (this *IntegrationSuite) confirmForDecommissionUi(path, cookie string) {
	page := this.pageForDecommissionUi(path, cookie)
	this.Contains(page, `<form class="sheet formcard confirm" method="post" action="`+path+`">`)

	status, header, body := this.postForm(path, cookie, this.csrfTokenFrom(page), url.Values{})

	this.Require().Equal(http.StatusSeeOther, status, body)
	this.Equal("/participants/petstore_api", header.Get("Location"))
}

func (this *IntegrationSuite) TestDecommissionUi_TheConfirmationSaysWhoBreaksAndWhatIsRefused() {
	this.setUpDecommissionUi()
	this.deployForDecommissionUi("petstore_api", "staging")
	cookie := this.signInAsAdmin()
	expected := func(who string, dependents ...string) []string {
		return append(append([]string{"Decommission petstore_api in staging?"}, dependents...),
			"Do this once petstore_api is turned off in staging. The broker turns nothing off: it stops counting it as running there.",
			who,
			"The broker will refuse can-i-deploy and record-deployment of petstore_api to staging. Once it is decommissioned in every environment where it ran, the broker refuses them everywhere, and publish too.",
			"The states shown for the other participants stay as they are until their next can-i-deploy: one blocked by petstore_api shows Blocked, and one that depends on it can still show Can deploy.",
			"Its contracts and its history stay, and Reactivate undoes this.",
			"Decommission",
			"Cancel",
		)
	}

	this.Equal(expected("petstore_api 1.0.0 runs in staging, and nobody running there depends on it."), this.decommissionUiTexts(this.pageForDecommissionUi(decommissionUiPath, cookie)))

	this.deployForDecommissionUi("petstore_web", "staging")
	this.Equal(expected("petstore_api 1.0.0 runs in staging, and what is listed above breaks without it.",
		"These participants depend on it:",
		"petstore_web running in staging · newest published",
	), this.decommissionUiTexts(this.pageForDecommissionUi(decommissionUiPath, cookie)))

	this.confirmForDecommissionUi(decommissionUiPath, cookie)
	this.confirmForDecommissionUi(decommissionUiReactivatePath, cookie)
	this.Equal(expected("petstore_api does not run in staging, so nobody breaks there."), this.decommissionUiTexts(this.pageForDecommissionUi(decommissionUiPath, cookie)))
}

func (this *IntegrationSuite) TestDecommissionUi_DecommissionsAndReactivatesFromTheOverview() {
	this.setUpDecommissionUi()
	this.deployForDecommissionUi("petstore_api", "staging")
	cookie := this.signInAsAdmin()
	decommission := `<a class="btn sm danger" href="` + decommissionUiPath + `">Decommission</a>`
	reactivate := `<a class="btn sm" href="` + decommissionUiReactivatePath + `">Reactivate</a>`
	page := this.pageForDecommissionUi("/participants/petstore_api", cookie)
	this.Equal([]string{decommission, ""}, decommissionUiActionsOf(page))
	this.NotContains(page, decommissionUiMark)

	this.confirmForDecommissionUi(decommissionUiPath, cookie)

	page = this.pageForDecommissionUi("/participants/petstore_api", cookie)
	this.Contains(page, `<span>participant decommissioned: petstore_api</span>`)
	this.Equal([]string{reactivate, ""}, decommissionUiActionsOf(page))
	this.Contains(page, `<h1 class="mono">petstore_api `+decommissionUiMark+`</h1>`)
	this.Equal(2, strings.Count(page, `</svg>Decommissioned</span>`))
	this.Contains(this.pageForDecommissionUi("/participants", cookie), `petstore_api</a> `+decommissionUiMark)
	version := this.pageForDecommissionUi("/participants/petstore_api/versions/1.0.0", cookie)
	this.Contains(version, decommissionUiMark+`</h1>`)
	this.Equal(2, strings.Count(version, `</svg>Decommissioned</span>`))
	this.Equal(3, strings.Count(this.pageForDecommissionUi("/compatibility?tab=all&name=petstore_api", cookie), `</svg>Decommissioned</span>`), "two cells and the legend")
	for _, tab := range []string{"/versions", "/deployments", "/checks"} {
		this.Contains(this.pageForDecommissionUi("/participants/petstore_api"+tab, cookie), decommissionUiMark)
	}

	this.Equal([]string{
		"Reactivate petstore_api in staging?",
		"The broker accepts can-i-deploy and record-deployment of petstore_api to staging again, and publish too if it was refused.",
		"petstore_api does not run in staging until its next deployment.",
		"Reactivate",
		"Cancel",
	}, this.decommissionUiTexts(this.pageForDecommissionUi(decommissionUiReactivatePath, cookie)))
	this.confirmForDecommissionUi(decommissionUiReactivatePath, cookie)

	page = this.pageForDecommissionUi("/participants/petstore_api", cookie)
	this.Contains(page, `<span>participant reactivated: petstore_api</span>`)
	this.Equal([]string{decommission, ""}, decommissionUiActionsOf(page))
	this.NotContains(page, decommissionUiMark)
}

func (this *IntegrationSuite) TestDecommissionUi_ADecommissionOfADeletedEnvironmentIsListedAndUndone() {
	this.setUpDecommissionUi()
	this.deployForDecommissionUi("petstore_api", "staging")
	cookie := this.signInAsAdmin()
	this.confirmForDecommissionUi(decommissionUiPath, cookie)
	row := `<th scope="row"><span class="badge env">staging</span></th>`

	for _, environmentID := range []int{1, 2} {
		_, err := this.Pool.Exec(context.Background(), `DELETE FROM environments WHERE id = $1`, environmentID)
		this.Require().NoError(err)
		page := this.pageForDecommissionUi("/participants/petstore_api", cookie)
		this.Contains(page, row)
		this.Contains(page, `<span class="mx-why">environment deleted</span>`)
		this.Contains(page, `href="`+decommissionUiReactivatePath+`">Reactivate</a>`)
	}

	this.Equal([]string{
		"Reactivate petstore_api in staging?",
		"staging was deleted, so petstore_api can't be deployed there again. The broker accepts petstore_api in the other environments, except where it is still decommissioned. If that is every other environment where it ran, the broker refuses it everywhere.",
		"Reactivate",
		"Cancel",
	}, this.decommissionUiTexts(this.pageForDecommissionUi(decommissionUiReactivatePath, cookie)))
	this.confirmForDecommissionUi(decommissionUiReactivatePath, cookie)
	page := this.pageForDecommissionUi("/participants/petstore_api", cookie)
	this.NotContains(page, row)
	this.NotContains(page, decommissionUiMark)
	this.Contains(page, "No environments yet.")
}

func (this *IntegrationSuite) TestDecommissionUi_OnlyTheAdminSeesTheButtons() {
	this.setUpDecommissionUi()
	this.deployForDecommissionUi("petstore_api", "staging")
	this.deployForDecommissionUi("petstore_web", "staging")
	adminCookie, writerCookie := this.signInAsAdmin(), this.signInAsUser(suiteWriterEmail, suiteWriterPassword)

	this.Equal([]string{
		`<a class="btn sm danger" href="` + decommissionUiPath + `">Decommission</a>`,
		`<a class="btn sm danger" href="/participants/petstore_web/environments/1/decommission">Decommission</a>`,
	}, decommissionUiActionsOf(this.pageForDecommissionUi("/environments/1", adminCookie)))
	for _, path := range []string{"/environments/1", "/participants/petstore_api"} {
		page := this.pageForDecommissionUi(path, writerCookie)
		this.NotContains(page, "/decommission", path)
		this.NotContains(page, `<span class="sr">Actions</span>`, path)
	}

	this.confirmForDecommissionUi(decommissionUiPath, adminCookie)
	page := this.pageForDecommissionUi("/participants/petstore_api", writerCookie)
	this.Contains(page, decommissionUiMark)
	this.NotContains(page, "Reactivate")
}

func (this *IntegrationSuite) TestDecommissionUi_WhatCannotBeDoneAnswersAnErrorPageThatLeadsBack() {
	this.setUpDecommissionUi()
	this.deployForDecommissionUi("petstore_api", "staging")
	cookie := this.signInAsAdmin()
	csrfToken := this.csrfTokenFrom(this.pageForDecommissionUi("/participants", cookie))
	this.confirmForDecommissionUi(decommissionUiPath, cookie)
	backToParticipant := `<a class="btn primary" href="/participants/petstore_api">Back to petstore_api</a>`

	for path, expected := range map[string]struct {
		status      int
		title, back string
	}{
		decommissionUiPath: {http.StatusConflict, "Participant is already decommissioned in this environment", backToParticipant},
		"/participants/petstore_api/environments/2/decommission": {http.StatusConflict, "Participant never ran in this environment", backToParticipant},
		"/participants/petstore_api/environments/9/decommission": {http.StatusNotFound, "No environment with ID 9", backToParticipant},
		"/participants/petstore_x/environments/1/decommission":   {http.StatusNotFound, "No participant named petstore_x", `<a class="btn primary" href="/participants">Back to participants</a>`},
		"/participants/petstore_api/environments/x/decommission": {http.StatusNotFound, "Not Found", ""},
		"/participants/petstore_api/decommissions/9/reactivate":  {http.StatusNotFound, "Decommission not found", backToParticipant},
		"/participants/petstore_x/decommissions/1/reactivate":    {http.StatusNotFound, "No participant named petstore_x", ""},
		"/participants/petstore_api/decommissions/x/reactivate":  {http.StatusNotFound, "Not Found", ""},
	} {
		getStatus, _, shown := this.getPage(path, cookie)
		postStatus, _, posted := this.postForm(path, cookie, csrfToken, url.Values{})

		for method, page := range map[string]string{"GET": shown, "POST": posted} {
			this.Contains(page, "<h1>"+expected.title+"</h1>", method+" "+path)
			this.Contains(page, expected.back, method+" "+path)
		}
		this.Equal([]int{expected.status, expected.status}, []int{getStatus, postStatus}, path)
	}
	this.Equal(1, this.countRows("decommissions"))
}
