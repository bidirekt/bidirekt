package integration_test

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showEnvironmentReaderEmail    = "reader@x.com"
	showEnvironmentReaderPassword = "reader-correct-horse-battery"
)

const showEnvironmentAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pets
    /pets/*:
      get:
        responses:
          200: Pet
          404: ~
    /pets/*/adopt:
      post:
        responses:
          204: ~
schemas:
  Pets:
    type: array
    items: { ref: Pet }
  Pet:
    type: object
    properties:
      id: { type: string }
`

const showEnvironmentWebBreakingContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: Pets
      /pets/*:
        get:
          responses:
            200: Pet
      /pets/*/adopt:
        post:
          responses:
            200: ~
  petstore_reviews:
    rest:
      /reviews:
        get:
          responses:
            200: ~
  petstore_admin:
    rest:
      /admin:
        get:
          responses:
            200: ~
  ghost:
    rest:
      /ghosts:
        get:
          responses:
            200: ~
schemas:
  Pets:
    type: array
    items: { ref: Pet }
  Pet:
    type: object
    properties:
      id: { type: string }
      status: { type: string }
`

const showEnvironmentWebCompatibleContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
            404: ~
`

const showEnvironmentReviewsContract = `contract: bidirekt
provides:
  rest:
    /reviews:
      get:
        responses:
          200: ~
`

var showEnvironmentParticipantName = regexp.MustCompile(`<td><a class="name" href="/participants/[a-z0-9_]+">([a-z0-9_]+)</a></td>`)

func (this *IntegrationSuite) mustPostForShowEnvironment(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) createForShowEnvironment(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForShowEnvironment("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForShowEnvironment("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForShowEnvironment(participant, version, content string) {
	this.mustPostForShowEnvironment("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForShowEnvironment(participant, version, environment string) {
	this.mustPostForShowEnvironment("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForShowEnvironment(participant, version, environment string) {
	this.mustPostForShowEnvironment("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) environmentPathForShowEnvironment(environment string) string {
	var environmentID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, environment).Scan(&environmentID))

	return "/environments/" + strconv.FormatInt(environmentID, 10)
}

func (this *IntegrationSuite) productionForShowEnvironment() {
	this.createForShowEnvironment([]string{"production", "staging"}, []string{"petstore_web", "petstore_api", "petstore_reviews", "petstore_admin"})
	this.publishForShowEnvironment("petstore_api", "1.3.0", showEnvironmentAPIContract)
	this.publishForShowEnvironment("petstore_api", "1.4.0", showEnvironmentAPIContract)
	this.deployForShowEnvironment("petstore_api", "1.3.0", "production")
	this.deployForShowEnvironment("petstore_api", "1.4.0", "production")
	this.deployForShowEnvironment("petstore_api", "1.3.0", "production")
	this.deployForShowEnvironment("petstore_api", "1.4.0", "production")
	this.publishForShowEnvironment("petstore_reviews", "1.0.0", showEnvironmentReviewsContract)
	this.deployForShowEnvironment("petstore_reviews", "1.0.0", "staging")
	this.publishForShowEnvironment("petstore_web", "2.2.0", showEnvironmentWebCompatibleContract)
	this.deployForShowEnvironment("petstore_web", "2.2.0", "production")
	this.publishForShowEnvironment("petstore_web", "2.3.0", showEnvironmentWebBreakingContract)
	this.checkForShowEnvironment("petstore_web", "2.2.0", "production")
	this.checkForShowEnvironment("petstore_web", "2.3.0", "production")
}

func (this *IntegrationSuite) TestShowEnvironment_ShowsTheHeaderTheTabsAndWhatRunsNow() {
	this.productionForShowEnvironment()
	path := this.environmentPathForShowEnvironment("production")
	environmentID := strings.TrimPrefix(path, "/environments/")

	status, header, body := this.getPage(path, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))

	this.Contains(body, `<nav class="crumbs" aria-label="Breadcrumbs"><a href="/environments">environments</a><span aria-hidden="true">/</span><span aria-current="page">production</span></nav>`)
	this.Contains(body, `<h1 class="name">production</h1>`)
	this.Regexp(`<p class="sub">2 participants running · last deployment <time[^>]*>just now</time> · <a href="/compatibility\?tab=blocked&amp;environment=`+environmentID+`">1 blocked from coming in</a></p>`, body)
	this.Contains(body, `<a class="btn" href="`+path+`/rename">Rename</a>`)
	this.Contains(body, `<a href="`+path+`" aria-current="page">Running now <span class="count">2</span></a>`)
	this.Contains(body, `<a href="`+path+`/deployments">Deployments <span class="count">5</span></a>`)
	this.Contains(body, `<a href="`+path+`/checks">Checks <span class="count">2</span></a>`)
	this.Contains(body, `<form method="get" action="`+path+`" class="mx-filter" data-submit-on-change hx-sync="this:replace">`)
	this.NotContains(body, `>Filter</button>`)

	apiRunning := `<td><a class="name" href="/participants/petstore_api">petstore_api</a></td>
        <td><a class="ver" href="/participants/petstore_api/versions/1.4.0">1.4.0</a></td>`
	webRunning := `<td><a class="name" href="/participants/petstore_web">petstore_web</a></td>
        <td><a class="ver" href="/participants/petstore_web/versions/2.2.0">2.2.0</a></td>`
	this.Contains(body, `<th scope="col">Deployed</th>`)
	this.Contains(body, apiRunning)
	this.Contains(body, webRunning)
	this.Less(strings.Index(body, apiRunning), strings.Index(body, webRunning))
	this.Contains(body, `<td><time`)
	this.NotContains(body, `>petstore_reviews</a></td>`)
	this.Contains(body, `Showing 1–2 of 2`)

	this.NotContains(body, `History`)
	this.NotContains(body, `href="/checks/`)
	this.NotContains(body, `<div class="scroll">`)
}

func (this *IntegrationSuite) TestShowEnvironment_NothingBlockedHidesTheBlockedLink() {
	this.productionForShowEnvironment()

	_, _, body := this.getPage(this.environmentPathForShowEnvironment("staging"), this.signInAsAdmin())

	this.Contains(body, `<p class="sub">1 participant running · last deployment <time`)
	this.NotContains(body, `blocked from coming in`)
	this.NotContains(body, `/compatibility?tab=blocked`)
}

func (this *IntegrationSuite) TestShowEnvironment_FiltersRunningParticipantsByName() {
	this.productionForShowEnvironment()
	path := this.environmentPathForShowEnvironment("production")
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage(path+"?name=api", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<input class="input" type="search" id="name" name="name" value="api" placeholder="Filter by participant">`)
	this.Contains(body, `>petstore_api</a></td>`)
	this.NotContains(body, `>petstore_web</a></td>`)
	this.Contains(body, `Running now <span class="count">2</span>`)
	this.Contains(body, `Showing 1–1 of 1`)

	status, _, body = this.getPage(path+"?name=pay", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `No participant matching "pay" runs in <span class="name">production</span>.`)
	this.NotContains(body, `<table`)

	status, _, body = this.getPage(path+"?name=Petstore", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `value="Petstore" placeholder="Filter by participant">`)
	this.Contains(body, `>petstore_api</a></td>`)
}

func (this *IntegrationSuite) TestShowEnvironment_VersionLinksArePathEscapedAndDotVersionsHaveNoURL() {
	this.createForShowEnvironment([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.publishForShowEnvironment("petstore_api", "1.0/beta?rc", showEnvironmentAPIContract)
	this.deployForShowEnvironment("petstore_api", "1.0/beta?rc", "production")
	this.publishForShowEnvironment("petstore_web", "..", showEnvironmentWebCompatibleContract)
	this.deployForShowEnvironment("petstore_web", "..", "production")

	_, _, body := this.getPage(this.environmentPathForShowEnvironment("production"), this.signInAsAdmin())

	this.Contains(body, `<a class="ver" href="/participants/petstore_api/versions/1.0%2Fbeta%3Frc">1.0/beta?rc</a>`)
	this.Contains(body, `<span class="ver">..</span>`)
	this.NotContains(body, `/participants/petstore_web/versions/`)
}

func (this *IntegrationSuite) TestShowEnvironment_RunningNowSortedByteWise() {
	participants := []string{"ordersapi", "orders_web", "orders2"}
	this.createForShowEnvironment([]string{"production"}, participants)
	for _, participant := range participants {
		this.publishForShowEnvironment(participant, "1.0.0", showEnvironmentReviewsContract)
		this.deployForShowEnvironment(participant, "1.0.0", "production")
	}

	_, _, body := this.getPage(this.environmentPathForShowEnvironment("production"), this.signInAsAdmin())

	var names []string
	for _, match := range showEnvironmentParticipantName.FindAllStringSubmatch(body, -1) {
		names = append(names, match[1])
	}
	this.Equal([]string{"orders2", "orders_web", "ordersapi"}, names)
}

func (this *IntegrationSuite) TestShowEnvironment_JustCreatedSaysNothingRunsYet() {
	this.createForShowEnvironment([]string{"qa"}, nil)
	path := this.environmentPathForShowEnvironment("qa")
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage(path, cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<p class="sub">0 participants running · nothing deployed yet</p>`)
	this.Contains(body, `Running now <span class="count">0</span>`)
	this.Contains(body, `Deployments <span class="count">0</span>`)
	this.Contains(body, `Checks <span class="count">0</span>`)
	this.Contains(body, `<h2 class="h2">Nothing runs here yet</h2>`)
	this.Contains(body, `<code class="cmd">bidirekt record-deployment</code>`)
	this.NotContains(body, `class="mx-filter"`)
	this.NotContains(body, `<table`)

	status, _, _ = this.getPage(path+"?page=2", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestShowEnvironment_PaginatesRunningParticipantsAndRefusesInvalidPages() {
	this.createForShowEnvironment([]string{"production"}, []string{"petstore_reviews"})
	this.publishForShowEnvironment("petstore_reviews", "1.0.0", showEnvironmentReviewsContract)
	this.deployForShowEnvironment("petstore_reviews", "1.0.0", "production")
	_, err := this.Pool.Exec(context.Background(), `
		WITH added AS (
			INSERT INTO participants (name) SELECT 'svc_' || lpad(n::text, 2, '0') FROM generate_series(1, 25) n RETURNING id
		)
		INSERT INTO current_deployments (participant_id, environment_id, version, contract_id, deployed_at)
		SELECT added.id, cd.environment_id, cd.version, cd.contract_id, cd.deployed_at
		FROM added CROSS JOIN current_deployments cd`)
	this.Require().NoError(err)
	path := this.environmentPathForShowEnvironment("production")
	cookie := this.signInAsAdmin()

	status, _, first := this.getPage(path, cookie)
	this.Require().Equal(http.StatusOK, status, first)
	this.Contains(first, `Running now <span class="count">26</span>`)
	this.Contains(first, `<p class="sub">26 participants running · `)
	this.Contains(first, `Showing 1–25 of 26`)
	this.Contains(first, `href="`+path+`?page=2" rel="next"`)
	this.Contains(first, `>petstore_reviews</a></td>`)
	this.NotContains(first, `>svc_25</a></td>`)

	status, _, second := this.getPage(path+"?page=2", cookie)
	this.Require().Equal(http.StatusOK, status, second)
	this.Contains(second, `>svc_25</a></td>`)
	this.Contains(second, `Showing 26–26 of 26`)

	for _, page := range []string{"3", "0", "01", "+1", "", "abc"} {
		status, _, _ := this.getPage(path+"?page="+page, cookie)
		this.Equal(http.StatusNotFound, status, page)
	}
}

func (this *IntegrationSuite) TestShowEnvironment_UnknownOrInvalidIDIsNotFound() {
	this.createForShowEnvironment([]string{"production"}, nil)
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/environments/999999", cookie)
	this.Equal(http.StatusNotFound, status)
	this.Contains(body, "<h1>No environment with ID 999999</h1>")
	this.Contains(body, `<a class="btn primary" href="/environments">Back to environments</a>`)

	for _, id := range []string{"0", "01", "+1", "-1", "abc"} {
		status, header, body := this.getPage("/environments/"+id, cookie)
		this.Equal(http.StatusNotFound, status, id)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), id)
		this.Contains(body, "Not Found", id)
	}
}

func (this *IntegrationSuite) TestShowEnvironment_ReadUserSeesThePageWithoutWriteActions() {
	this.productionForShowEnvironment()
	this.createActiveUser(showEnvironmentReaderEmail, model.PermissionRead, showEnvironmentReaderPassword)

	status, _, body := this.getPage(this.environmentPathForShowEnvironment("production"),
		this.signInAsUser(showEnvironmentReaderEmail, showEnvironmentReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `1 blocked from coming in</a>`)
	this.NotContains(body, `/rename`)
}

func (this *IntegrationSuite) TestShowEnvironment_SignedOutIsRedirectedToSignIn() {
	this.createForShowEnvironment([]string{"production"}, nil)

	status, header, _ := this.getPage(this.environmentPathForShowEnvironment("production"), "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fenvironments%2F1", header.Get("Location"))
}
