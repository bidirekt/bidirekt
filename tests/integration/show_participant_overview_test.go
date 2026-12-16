package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
)

const participantOverviewAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      id: { type: string }
`

const participantOverviewWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet
  ghost:
    rest:
      /ghosts:
        get:
          responses:
            200: ~
schemas:
  Pet:
    type: object
    properties:
      id: { type: string }
`

const participantOverviewAdminContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
`

func (this *IntegrationSuite) mustPostForParticipantOverview(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) publishForParticipantOverview(participant, version, content string) {
	this.mustPostForParticipantOverview("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForParticipantOverview(participant, version, environment string) {
	this.mustPostForParticipantOverview("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForParticipantOverview(participant, version, environment string) (checkID int64) {
	this.mustPostForParticipantOverview("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	return checkID
}

func (this *IntegrationSuite) environmentIDForParticipantOverview(name string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))

	return strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) seedForParticipantOverview() {
	for _, environment := range []string{"staging", "production", "sandbox"} {
		this.mustPostForParticipantOverview("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"petstore_api", "petstore_web", "petstore_admin"} {
		this.mustPostForParticipantOverview("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishForParticipantOverview("petstore_api", "1.0.0", participantOverviewAPIContract)
	this.deployForParticipantOverview("petstore_api", "1.0.0", "staging")
	this.deployForParticipantOverview("petstore_api", "1.0.0", "production")
	this.publishForParticipantOverview("petstore_web", "2.0.0", participantOverviewWebContract)
	this.deployForParticipantOverview("petstore_web", "2.0.0", "staging")
	this.publishForParticipantOverview("petstore_admin", "1.0.0", participantOverviewAdminContract)
	this.deployForParticipantOverview("petstore_admin", "1.0.0", "production")
}

func (this *IntegrationSuite) TestShowParticipantOverview_ShowsTheNewestVersionInEachEnvironmentInOrder() {
	this.seedForParticipantOverview()
	blockedID := this.checkForParticipantOverview("petstore_web", "2.0.0", "production")
	staging := this.environmentIDForParticipantOverview("staging")
	production := this.environmentIDForParticipantOverview("production")
	sandbox := this.environmentIDForParticipantOverview("sandbox")

	status, header, body := this.getPage("/participants/petstore_web", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Contains(body, `<p class="sub">Calls 2 participants · called by none · newest published <time`)
	this.Contains(body, `<a href="/participants/petstore_web" aria-current="page">Overview <span class="count">3</span></a>`)
	this.Contains(body, `<h2 class="h2">Can the newest go everywhere?</h2>`)

	rows := strings.Split(body[strings.Index(body, `Can the newest go everywhere?`):strings.Index(body, `<div class="grid2">`)], "<tr>")[2:]
	this.Require().Len(rows, 3)
	this.Contains(rows[0], `<a class="badge env" href="/environments/`+staging+`">staging</a>`)
	this.Contains(rows[0], `Deployed</span><span class="mx-why">running <span class="ver">2.0.0</span></span>`)
	this.Contains(rows[1], `<a class="badge env" href="/environments/`+production+`">production</a>`)
	this.Contains(rows[1], `<a class="mx-st bad" href="/checks/`+strconv.FormatInt(blockedID, 10)+`">`)
	this.Contains(rows[1], `Blocked</a><span class="mx-why">needs <span class="name">ghost</span> deployed</span><span class="mx-why">not deployed · checked <time`)
	this.NotContains(rows[1], `breaks`)
	this.Contains(rows[2], `<a class="badge env" href="/environments/`+sandbox+`">sandbox</a>`)
	this.Contains(rows[2], `Not checked yet</span><span class="mx-why">not deployed</span>`)
}

func (this *IntegrationSuite) TestShowParticipantOverview_ListsCallsAndCalledBy() {
	this.seedForParticipantOverview()
	cookie := this.signInAsAdmin()

	_, _, web := this.getPage("/participants/petstore_web", cookie)
	this.Contains(web, `<li><span class="role">PROVIDER</span><span class="name">ghost</span></li>`)
	this.Contains(web, `<li><span class="role">PROVIDER</span><a class="name" href="/participants/petstore_api">petstore_api</a></li>`)
	this.Less(strings.Index(web, `>ghost</span></li>`), strings.Index(web, `>petstore_api</a></li>`))
	this.Contains(web, `No participant calls <span class="name">petstore_web</span>.`)

	_, _, api := this.getPage("/participants/petstore_api", cookie)
	this.Contains(api, `<p class="sub">Calls none · called by 2 participants · newest published <time`)
	this.Contains(api, `<span class="name">petstore_api</span> calls no participant.`)
	this.Contains(api, `<li><span class="role">CONSUMER</span><a class="name" href="/participants/petstore_admin">petstore_admin</a></li>`)
	this.Contains(api, `<li><span class="role">CONSUMER</span><a class="name" href="/participants/petstore_web">petstore_web</a></li>`)
	this.Contains(api, `Showing 1–2 of 2`)
}

func (this *IntegrationSuite) TestShowParticipantOverview_PaginatesCallsAndCalledByIndependently() {
	this.mustPostForParticipantOverview("/api/environments", `{"environment":"production"}`)
	this.mustPostForParticipantOverview("/api/participants", `{"participant":"petstore_web"}`)
	var consumes strings.Builder
	consumes.WriteString("contract: bidirekt\nconsumes:\n")
	for i := 1; i <= 26; i++ {
		consumes.WriteString("  provider_" + strconv.Itoa(100+i) + ":\n    rest:\n      /pets:\n        get:\n          responses:\n            200: ~\n")
	}
	this.publishForParticipantOverview("petstore_web", "1.0.0", consumes.String())
	cookie := this.signInAsAdmin()

	status, _, first := this.getPage("/participants/petstore_web", cookie)
	this.Require().Equal(http.StatusOK, status, first)
	this.Equal(25, strings.Count(first, `<span class="role">PROVIDER</span>`))
	this.Contains(first, `<a href="/participants/petstore_web?calls_page=2" rel="next">Next ›</a>`)

	status, _, second := this.getPage("/participants/petstore_web?calls_page=2", cookie)
	this.Require().Equal(http.StatusOK, status, second)
	this.Equal(1, strings.Count(second, `<span class="role">PROVIDER</span>`))
	this.Contains(second, `<span class="name">provider_126</span>`)

	for _, query := range []string{"?calls_page=3", "?calls_page=0", "?called_by_page=2", "?called_by_page=x"} {
		status, _, _ = this.getPage("/participants/petstore_web"+query, cookie)
		this.Equal(http.StatusNotFound, status, query)
	}
}

func (this *IntegrationSuite) TestShowParticipantOverview_NeverPublishedSaysThereIsNothingToShow() {
	this.mustPostForParticipantOverview("/api/environments", `{"environment":"production"}`)
	this.mustPostForParticipantOverview("/api/participants", `{"participant":"petstore_admin"}`)

	status, _, body := this.getPage("/participants/petstore_admin", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<p class="sub">Calls none · called by none · never published</p>`)
	this.Contains(body, `<p class="pad muted">never published — nothing to show yet</p>`)
	this.NotContains(body, `<table`)
}

func (this *IntegrationSuite) TestShowParticipantOverview_UnknownParticipantAndTheRelationsTabAreNotFound() {
	this.mustPostForParticipantOverview("/api/participants", `{"participant":"petstore_web"}`)
	cookie := this.signInAsAdmin()

	for _, path := range []string{"/participants/ghost", "/participants/petstore_web/relations"} {
		status, header, body := this.getPage(path, cookie)
		this.Equal(http.StatusNotFound, status, path)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), path)
		this.Contains(body, `<div class="code-n">404</div>`, path)
	}
	_, _, ghost := this.getPage("/participants/ghost", cookie)
	this.Contains(ghost, "<h1>No participant named ghost</h1>")
}

func (this *IntegrationSuite) TestShowParticipantOverview_SignedOutIsRedirectedToSignIn() {
	this.mustPostForParticipantOverview("/api/participants", `{"participant":"petstore_web"}`)

	status, header, _ := this.getPage("/participants/petstore_web", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fparticipants%2Fpetstore_web", header.Get("Location"))
}
