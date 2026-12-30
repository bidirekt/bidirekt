package integration_test

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
)

const (
	deleteParticipantUiName   = "stafit-app"
	deleteParticipantUiPath   = "/participants/" + deleteParticipantUiName + "/delete"
	deleteParticipantUiOthers = "Checks of other participants stay. One blocked by stafit-app shows as blocked until its next can-i-deploy."
	deleteParticipantUiForm   = `<form class="sheet formcard confirm" method="post" action="` + deleteParticipantUiPath + `">`

	deleteParticipantUiProvider = `contract: bidirekt
provides:
  rest:
    /app:
      get:
        responses:
          200: ~
`
	deleteParticipantUiConsumer = `contract: bidirekt
consumes:
  stafit-app:
    rest:
      /app:
        get:
          responses:
            200: ~
`
	deleteParticipantUiConsumesNobody = `contract: bidirekt
provides:
  rest:
    /config:
      get:
        responses:
          200: ~
`

	deleteParticipantUiFederation = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@override"])
`
	deleteParticipantUiPetSDL = deleteParticipantUiFederation + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  price: Int! @shareable
}
`
	deleteParticipantUiConflictingPriceSDL = deleteParticipantUiFederation + `
type Pet @key(fields: "id") {
  id: ID!
  price: String! @shareable
}
`
	deleteParticipantUiOverridingPriceSDL = deleteParticipantUiFederation + `
type Pet @key(fields: "id") {
  id: ID!
  price: Int! @shareable @override(from: "petstore_legacy")
}
`
	deleteParticipantUiGraphConsumer = `contract: bidirekt
consumes:
  store:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {type: object, nullable: true, properties: {price: {type: integer}}}
`
)

var (
	deleteParticipantUiContent = regexp.MustCompile(`(?s)<div class="head">.*</main>`)
	deleteParticipantUiTag     = regexp.MustCompile(`<[^>]*>`)
)

// deleteParticipantUiTexts reads the title of the page and every line of text below it, as a person sees them.
func (this *IntegrationSuite) deleteParticipantUiTexts(page string) []string {
	content := strings.ReplaceAll(deleteParticipantUiContent.FindString(page), "</button>", "\n")
	this.Require().NotEmpty(content, page)

	var texts []string
	for line := range strings.Lines(content) {
		if text := strings.TrimSpace(html.UnescapeString(deleteParticipantUiTag.ReplaceAllString(line, ""))); text != "" {
			texts = append(texts, text)
		}
	}

	return texts
}

func (this *IntegrationSuite) mustPostForDeleteParticipantUi(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) setUpDeleteParticipantUi(participants ...string) {
	for _, environment := range []string{"production", "staging", "dev"} {
		this.mustPostForDeleteParticipantUi("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForDeleteParticipantUi("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForDeleteParticipantUi(participant, version, content string, environments ...string) {
	this.mustPostForDeleteParticipantUi("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
	this.deployForDeleteParticipantUi(participant, version, environments...)
}

func (this *IntegrationSuite) deployForDeleteParticipantUi(participant, version string, environments ...string) {
	for _, environment := range environments {
		this.mustPostForDeleteParticipantUi("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
	}
}

func (this *IntegrationSuite) deployBrokenGraphForDeleteParticipantUi() {
	this.setUpDeleteParticipantUi("petstore_api", "petstore_legacy", "petstore_prices", "petstore_web")
	for _, subgraph := range []struct{ name, sdl string }{
		{"petstore_api", deleteParticipantUiPetSDL},
		{"petstore_legacy", deleteParticipantUiConflictingPriceSDL},
		{"petstore_prices", deleteParticipantUiOverridingPriceSDL},
	} {
		this.mustPostForDeleteParticipantUi("/api/contracts", this.publishBody(subgraph.name, "1.0.0",
			contractFragment{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: store\n"},
			contractFragment{"schema.graphqls", subgraph.sdl}))
		this.deployForDeleteParticipantUi(subgraph.name, "1.0.0", "production", "staging")
	}
}

func (this *IntegrationSuite) TestDeleteParticipantUi_NobodyDependsOnIt_ConfirmsWithTheCounts() {
	this.setUpDeleteParticipantUi(deleteParticipantUiName)
	cookie := this.signInAsAdmin()
	show := func() (texts []string, page string) {
		status, _, page := this.getPage(deleteParticipantUiPath, cookie)
		this.Require().Equal(http.StatusOK, status, page)

		return this.deleteParticipantUiTexts(page), page
	}

	texts, page := show()
	this.Equal([]string{
		"Delete stafit-app?",
		"Nobody depends on stafit-app. Deleting it frees the name. Its 0 versions, 0 deployments and 0 checks stay in the history.",
		deleteParticipantUiOthers,
		"This can't be undone.",
		"Type stafit-app to confirm",
		"Delete participant",
		"Cancel",
	}, texts)
	this.Contains(page, "<title>Delete stafit-app? · Bidirekt</title>")
	this.Contains(page, deleteParticipantUiForm)
	this.Contains(page, `<button type="submit" class="btn danger">Delete participant</button><a class="btn" href="/participants/stafit-app">Cancel</a>`)

	this.publishForDeleteParticipantUi(deleteParticipantUiName, "1.0.0", deleteParticipantUiProvider, "production")
	this.mustPostForDeleteParticipantUi("/api/can-i-deploy", `{"participant":"stafit-app","version":"1.0.0","environment":"production"}`)
	texts, _ = show()
	this.Equal([]string{
		"Delete stafit-app?",
		"Nobody depends on stafit-app. Deleting it frees the name. Its 1 version, 1 deployment and 1 check stay in the history.",
		"It runs in production. Any provider it calls there will no longer be protected from changes that break it.",
		deleteParticipantUiOthers,
		"This can't be undone.",
		"Type stafit-app to confirm",
		"Delete participant",
		"Cancel",
	}, texts)

	this.publishForDeleteParticipantUi(deleteParticipantUiName, "2.0.0", deleteParticipantUiConsumesNobody, "staging")
	this.mustPostForDeleteParticipantUi("/api/can-i-deploy", `{"participant":"stafit-app","version":"2.0.0","environment":"production"}`)
	texts, _ = show()
	this.Contains(texts, "Nobody depends on stafit-app. Deleting it frees the name. Its 2 versions, 2 deployments and 2 checks stay in the history.")
	this.Contains(texts, "It runs in production and staging. Any provider it calls there will no longer be protected from changes that break it.")

	this.deployForDeleteParticipantUi(deleteParticipantUiName, "2.0.0", "dev")
	texts, _ = show()
	this.Contains(texts, "It runs in production, staging and dev. Any provider it calls there will no longer be protected from changes that break it.")
	this.Equal(1, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipantUi_InUse_ListsWhoDependsOnItAndWhy() {
	this.setUpDeleteParticipantUi(deleteParticipantUiName, "stafit_admin", "stafit_site", "stafit_web")
	this.publishForDeleteParticipantUi("stafit_admin", "1.0.0", deleteParticipantUiConsumer)
	this.publishForDeleteParticipantUi("stafit_site", "1.0.0", deleteParticipantUiConsumer, "production", "staging")
	this.publishForDeleteParticipantUi("stafit_site", "2.0.0", deleteParticipantUiConsumesNobody)
	this.publishForDeleteParticipantUi("stafit_web", "1.0.0", deleteParticipantUiConsumer, "production")

	status, _, page := this.getPage(deleteParticipantUiPath, this.signInAsAdmin())

	this.Equal(http.StatusOK, status)
	this.Equal([]string{
		"stafit-app can't be deleted",
		"These participants depend on it:",
		"stafit_admin newest published",
		"stafit_site running in production, staging",
		"stafit_web running in production · newest published",
		"Back to stafit-app",
	}, this.deleteParticipantUiTexts(page))
	for _, dependent := range []string{"stafit_admin", "stafit_site", "stafit_web"} {
		this.Contains(page, `<a class="name" href="/participants/`+dependent+`">`+dependent+`</a>`)
	}
	this.Contains(page, `<a class="btn" href="/participants/stafit-app">Back to stafit-app</a>`)
	this.NotContains(page, deleteParticipantUiForm)
	this.NotContains(page, "btn danger")
}

func (this *IntegrationSuite) TestDeleteParticipantUi_BrokenGraphs_AreListedOneBlockEachWithTheirErrors() {
	this.deployBrokenGraphForDeleteParticipantUi()
	cookie := this.signInAsAdmin()
	graphs := []string{
		"The graph store would stop composing in production:",
		"petstore_api 1.0.0 resolves Pet.price as Int!, but petstore_legacy 1.0.0 as String!",
		"The graph store would stop composing in staging:",
		"petstore_api 1.0.0 resolves Pet.price as Int!, but petstore_legacy 1.0.0 as String!",
	}

	status, _, page := this.getPage("/participants/petstore_prices/delete", cookie)

	this.Equal(http.StatusOK, status)
	this.Equal(append(append([]string{"petstore_prices can't be deleted"}, graphs...), "Back to petstore_prices"), this.deleteParticipantUiTexts(page))
	this.NotContains(page, "btn danger")

	this.publishForDeleteParticipantUi("petstore_web", "1.0.0", deleteParticipantUiGraphConsumer)
	_, _, page = this.getPage("/participants/petstore_prices/delete", cookie)
	this.Equal(append(append([]string{
		"petstore_prices can't be deleted",
		"These participants depend on it:",
		"petstore_web newest published",
	}, graphs...), "Back to petstore_prices"), this.deleteParticipantUiTexts(page))
}

func (this *IntegrationSuite) TestDeleteParticipantUi_Deletes_AndTheListSaysSo() {
	this.setUpDeleteParticipantUi(deleteParticipantUiName, "stafit_app")
	this.publishForDeleteParticipantUi(deleteParticipantUiName, "1.0.0", deleteParticipantUiProvider, "production")
	cookie := this.signInAsAdmin()
	_, _, confirmation := this.getPage(deleteParticipantUiPath, cookie)

	status, header, _ := this.postForm(deleteParticipantUiPath, cookie, this.csrfTokenFrom(confirmation), url.Values{"name": {deleteParticipantUiName}})

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/participants", header.Get("Location"))
	this.Equal(1, this.countRows("participants"))
	_, _, list := this.getPage("/participants", cookie)
	this.Contains(list, `<div class="flash" role="status">`)
	this.Contains(list, `<span>participant deleted: stafit-app</span>`)
	this.NotContains(list, `href="/participants/stafit-app"`)
	this.Contains(list, `href="/participants/stafit_app"`)
	_, _, list = this.getPage("/participants", cookie)
	this.NotContains(list, "participant deleted")
}

func (this *IntegrationSuite) TestDeleteParticipantUi_AnotherTypedNameIsRefusedAtTheField() {
	this.setUpDeleteParticipantUi(deleteParticipantUiName)
	cookie := this.signInAsAdmin()
	_, _, confirmation := this.getPage(deleteParticipantUiPath, cookie)
	this.Contains(confirmation, `<input class="input" id="name" name="name" type="text" autocomplete="off" value="" required>`)
	this.NotContains(confirmation, "name-err")

	for name, form := range map[string]url.Values{
		"":            {},
		"stafit":      {"name": {"stafit"}},
		"Stafit-App":  {"name": {"Stafit-App"}},
		"stafit-app ": {"name": {"stafit-app "}},
	} {
		this.Run("typed "+name, func() {
			status, _, page := this.postForm(deleteParticipantUiPath, cookie, this.csrfTokenFrom(confirmation), form)

			this.Equal(http.StatusBadRequest, status)
			this.Contains(page, `value="`+name+`" required autofocus aria-invalid="true" aria-describedby="name-err">`)
			this.Regexp(`<p class="err" id="name-err">.*<span>Type stafit-app to confirm</span></p>`, page)
			this.Contains(page, deleteParticipantUiForm)
			this.Equal(1, this.countRows("participants"))
			this.Equal(0, this.countRows("registry_changes"))
		})
	}
}

func (this *IntegrationSuite) TestDeleteParticipantUi_InUseAndAnotherTypedName_ShowsTheInUsePage() {
	this.setUpDeleteParticipantUi(deleteParticipantUiName, "stafit_site")
	cookie := this.signInAsAdmin()
	_, _, confirmation := this.getPage(deleteParticipantUiPath, cookie)
	this.publishForDeleteParticipantUi("stafit_site", "1.0.0", deleteParticipantUiConsumer)

	status, _, page := this.postForm(deleteParticipantUiPath, cookie, this.csrfTokenFrom(confirmation), url.Values{"name": {"stafit"}})

	this.Equal(http.StatusConflict, status)
	this.Contains(page, "<h1>stafit-app can't be deleted</h1>")
	this.NotContains(page, deleteParticipantUiForm)
}

func (this *IntegrationSuite) TestDeleteParticipantUi_SomebodyStartedToDependOnIt_IsRefusedWithTheInUsePage() {
	this.setUpDeleteParticipantUi(deleteParticipantUiName, "stafit_site")
	cookie := this.signInAsAdmin()
	_, _, confirmation := this.getPage(deleteParticipantUiPath, cookie)
	this.Require().Contains(confirmation, deleteParticipantUiForm)
	this.publishForDeleteParticipantUi("stafit_site", "1.0.0", deleteParticipantUiConsumer)

	status, _, page := this.postForm(deleteParticipantUiPath, cookie, this.csrfTokenFrom(confirmation), url.Values{"name": {deleteParticipantUiName}})

	this.Equal(http.StatusConflict, status)
	this.Equal([]string{
		"stafit-app can't be deleted",
		"These participants depend on it:",
		"stafit_site newest published",
		"Back to stafit-app",
	}, this.deleteParticipantUiTexts(page))
	this.Equal(2, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipantUi_AnUnknownNameIsNotFound() {
	cookie := this.signInAsAdmin()
	_, _, list := this.getPage("/participants", cookie)
	csrfToken := this.csrfTokenFrom(list)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		this.Run(method, func() {
			request := httptest.NewRequest(method, deleteParticipantUiPath, nil)
			request.Header.Set("Origin", suitePublicURL)
			request.Header.Set("X-CSRF-Token", csrfToken)

			status, _, page := this.sendPageRequest(request, cookie)

			this.Equal(http.StatusNotFound, status)
			this.Contains(page, "<h1>No participant named stafit-app</h1>")
			this.Contains(page, `<a class="btn primary" href="/participants">Back to participants</a>`)
		})
	}
}
