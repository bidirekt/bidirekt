package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showParticipantVersionsReaderEmail    = "reader@x.com"
	showParticipantVersionsReaderPassword = "reader-correct-horse-battery"
)

const showParticipantVersionsAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

const showParticipantVersionsWebContract = `contract: bidirekt
provides:
  rest:
    /config:
      get:
        responses:
          200: ~
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
  petstore_reviews:
    rest:
      /reviews:
        get:
          responses:
            200: ~
  ghost:
    rest:
      /ghosts:
        get:
          responses:
            200: ~
`

const showParticipantVersionsWebConsumerContract = `contract: bidirekt
provides:
  rest:
    /reviews:
      get:
        responses:
          200: ~
consumes:
  petstore_web:
    rest:
      /config:
        get:
          responses:
            200: ~
`

func (this *IntegrationSuite) mustPostForShowParticipantVersions(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) createForShowParticipantVersions(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForShowParticipantVersions("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForShowParticipantVersions("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForShowParticipantVersions(participant, version, content string) {
	this.mustPostForShowParticipantVersions("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForShowParticipantVersions(participant, version, environment string) {
	this.mustPostForShowParticipantVersions("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) seedForShowParticipantVersions() {
	this.createForShowParticipantVersions(
		[]string{"staging", "production"},
		[]string{"petstore_api", "petstore_web", "petstore_reviews", "petstore_billing", "petstore_admin"},
	)
	this.publishForShowParticipantVersions("petstore_api", "1.0.0", showParticipantVersionsAPIContract)
	this.publishForShowParticipantVersions("petstore_web", "2.1.0", showParticipantVersionsWebContract)
	this.publishForShowParticipantVersions("petstore_web", "2.2.0", showParticipantVersionsWebContract)
	this.publishForShowParticipantVersions("petstore_web", "2.3.0", showParticipantVersionsWebContract)
	this.deployForShowParticipantVersions("petstore_web", "2.1.0", "production")
	this.deployForShowParticipantVersions("petstore_web", "2.2.0", "production")
	this.deployForShowParticipantVersions("petstore_web", "2.3.0", "staging")
	this.publishForShowParticipantVersions("petstore_reviews", "1.0.0", showParticipantVersionsWebConsumerContract)
	this.deployForShowParticipantVersions("petstore_reviews", "1.0.0", "staging")
	this.publishForShowParticipantVersions("petstore_billing", "1.0.0", showParticipantVersionsWebConsumerContract)
	this.mustPostForShowParticipantVersions("/api/can-i-deploy", `{"participant":"petstore_web","version":"2.3.0","environment":"production"}`)
}

func (this *IntegrationSuite) environmentPathForShowParticipantVersions(name string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))

	return "/environments/" + strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) TestShowParticipantVersions_ShowsTheHeaderWithCallsCalledByNewestPublishedAndTabCounts() {
	this.seedForShowParticipantVersions()

	status, header, body := this.getPage("/participants/petstore_web/versions", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(body, `<nav class="crumbs" aria-label="Breadcrumbs"><a href="/participants">participants</a><span aria-hidden="true">/</span><span aria-current="page">petstore_web</span></nav>`)
	this.Contains(body, `<h1 class="mono">petstore_web</h1>`)
	this.Contains(body, `<p class="sub">Calls 3 participants · called by 1 participant · newest published <time class="time" datetime="`)
	this.Contains(body, `<a href="/participants/petstore_web">Overview <span class="count">2</span></a>`)
	this.Contains(body, `<a href="/participants/petstore_web/versions" aria-current="page">Versions <span class="count">3</span></a>`)
	this.Contains(body, `<a href="/participants/petstore_web/deployments">Deployments <span class="count">3</span></a>`)
	this.Contains(body, `<a href="/participants/petstore_web/checks">Checks <span class="count">1</span></a>`)
	this.NotContains(body, `/relations`)
}

func (this *IntegrationSuite) TestShowParticipantVersions_CalledByCountsOnlyConsumersWhoseRunningVersionCallsIt() {
	this.createForShowParticipantVersions([]string{"production"}, []string{"petstore_web", "petstore_reviews"})
	this.publishForShowParticipantVersions("petstore_web", "1.0.0", showParticipantVersionsAPIContract)
	this.publishForShowParticipantVersions("petstore_reviews", "1.0.0", showParticipantVersionsWebConsumerContract)
	this.publishForShowParticipantVersions("petstore_reviews", "2.0.0", showParticipantVersionsAPIContract)
	this.deployForShowParticipantVersions("petstore_reviews", "2.0.0", "production")

	_, _, body := this.getPage("/participants/petstore_web/versions", this.signInAsAdmin())

	this.Contains(body, `<p class="sub">Calls none · called by none · newest published`)

	this.deployForShowParticipantVersions("petstore_reviews", "1.0.0", "production")

	_, _, body = this.getPage("/participants/petstore_web/versions", this.signInAsAdmin())

	this.Contains(body, `<p class="sub">Calls none · called by 1 participant · newest published`)
}

func (this *IntegrationSuite) TestShowParticipantVersions_ListsVersionsNewestFirstWithPublishTimeAndWhereRunningNow() {
	this.seedForShowParticipantVersions()
	production := this.environmentPathForShowParticipantVersions("production")
	staging := this.environmentPathForShowParticipantVersions("staging")

	_, _, body := this.getPage("/participants/petstore_web/versions", this.signInAsAdmin())

	rows := []string{
		`<td><span class="badges"><a class="ver" href="/participants/petstore_web/versions/2.3.0">2.3.0</a><span class="latest">newest</span></span></td>`,
		`<td><span class="badges"><a class="ver" href="/participants/petstore_web/versions/2.2.0">2.2.0</a></span></td>`,
		`<td><span class="badges"><a class="ver" href="/participants/petstore_web/versions/2.1.0">2.1.0</a></span></td>`,
	}
	previous := -1
	for _, row := range rows {
		at := strings.Index(body, row)
		this.Require().Greater(at, previous, row)
		previous = at
	}
	this.Equal(3, strings.Count(body, `<td><time class="time" datetime="`))
	this.Contains(body, `just now</time></td>`)
	this.Equal(1, strings.Count(body, `<span class="latest">newest</span>`))
	this.Contains(body, `<td><span class="badges"><a class="badge env" href="`+staging+`">staging</a></span></td>`)
	this.Contains(body, `<td><span class="badges"><a class="badge env" href="`+production+`">production</a></span></td>`)
	this.Contains(body, `<td><span class="muted">Not deployed</span></td>`)
	this.Contains(body, `Showing 1–3 of 3`)
}

func (this *IntegrationSuite) TestShowParticipantVersions_VersionLinksArePathEscapedAndDotVersionsHaveNoURL() {
	this.createForShowParticipantVersions(nil, []string{"petstore_api"})
	for _, version := range []string{".", "..", "1.0/beta?rc"} {
		this.publishForShowParticipantVersions("petstore_api", version, showParticipantVersionsAPIContract)
	}

	_, _, body := this.getPage("/participants/petstore_api/versions", this.signInAsAdmin())

	this.Contains(body, `<a class="ver" href="/participants/petstore_api/versions/1.0%2Fbeta%3Frc">1.0/beta?rc</a>`)
	this.Contains(body, `<td><span class="badges"><span class="ver">..</span></span></td>`)
	this.Contains(body, `<td><span class="badges"><span class="ver">.</span></span></td>`)
	this.Equal(1, strings.Count(body, `/participants/petstore_api/versions/`))
}

func (this *IntegrationSuite) TestShowParticipantVersions_NeverPublishedShowsTheEmptyStateWithBidirektPublish() {
	this.createForShowParticipantVersions(nil, []string{"petstore_admin"})
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/participants/petstore_admin/versions", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<p class="sub">Calls none · called by none · never published</p>`)
	this.Contains(body, `Versions <span class="count">0</span>`)
	this.Contains(body, `Deployments <span class="count">0</span>`)
	this.Contains(body, `Checks <span class="count">0</span>`)
	this.Contains(body, `<h2 class="h2">No versions yet</h2>`)
	this.Contains(body, `<code class="cmd">bidirekt publish</code>`)
	this.NotContains(body, `<table`)

	status, _, _ = this.getPage("/participants/petstore_admin/versions?page=2", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestShowParticipantVersions_PaginatesTwentyFivePerPage() {
	this.createForShowParticipantVersions(nil, []string{"petstore_api"})
	for i := 1; i <= 26; i++ {
		this.publishForShowParticipantVersions("petstore_api", "1."+strconv.Itoa(i)+".0", showParticipantVersionsAPIContract)
	}
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/participants/petstore_api/versions", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal(25, strings.Count(body, `<td><span class="badges"><a class="ver"`))
	this.Contains(body, `>1.26.0</a>`)
	this.NotContains(body, `>1.1.0</a>`)
	this.Contains(body, `Showing 1–25 of 26`)
	this.Contains(body, `<a href="/participants/petstore_api/versions?page=2" rel="next">Next ›</a>`)

	status, _, body = this.getPage("/participants/petstore_api/versions?page=2", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal(1, strings.Count(body, `<td><span class="badges"><a class="ver"`))
	this.Contains(body, `>1.1.0</a>`)
	this.Contains(body, `Showing 26–26 of 26`)
	this.Contains(body, `<a href="/participants/petstore_api/versions?page=1" rel="prev">‹ Previous</a>`)

	for _, page := range []string{"3", "0", "01", "+1", "", "abc"} {
		status, _, _ = this.getPage("/participants/petstore_api/versions?page="+page, cookie)
		this.Equal(http.StatusNotFound, status, page)
	}
}

func (this *IntegrationSuite) TestShowParticipantVersions_UnknownParticipantIsNotFound() {
	status, header, body := this.getPage("/participants/ghost/versions", this.signInAsAdmin())

	this.Equal(http.StatusNotFound, status)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Contains(body, "<h1>No participant named ghost</h1>")
	this.Contains(body, `<a class="btn primary" href="/participants">Back to participants</a>`)
}

func (this *IntegrationSuite) TestShowParticipantVersions_ReadUserSeesThePageWithoutWriteActions() {
	this.seedForShowParticipantVersions()
	this.createActiveUser(showParticipantVersionsReaderEmail, model.PermissionRead, showParticipantVersionsReaderPassword)

	status, _, body := this.getPage("/participants/petstore_web/versions", this.signInAsUser(showParticipantVersionsReaderEmail, showParticipantVersionsReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<h1 class="mono">petstore_web</h1>`)
	this.NotContains(body, `action="/participants`)
}

func (this *IntegrationSuite) TestShowParticipantVersions_SignedOutIsRedirectedToSignIn() {
	this.createForShowParticipantVersions(nil, []string{"petstore_web"})

	status, header, _ := this.getPage("/participants/petstore_web/versions", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fparticipants%2Fpetstore_web%2Fversions", header.Get("Location"))
}

func (this *IntegrationSuite) TestShowParticipantVersions_CountsOnlyTheParticipantsOwnRows() {
	this.seedForShowParticipantVersions()

	_, _, body := this.getPage("/participants/petstore_reviews/versions", this.signInAsAdmin())

	this.Contains(body, `<p class="sub">Calls 1 participant · called by 1 participant · newest published`)
	this.Contains(body, `Versions <span class="count">1</span>`)
	this.Contains(body, `Deployments <span class="count">1</span>`)
	this.Contains(body, `Checks <span class="count">0</span>`)
}
