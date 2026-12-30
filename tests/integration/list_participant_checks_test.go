package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	participantChecksReaderEmail    = "reader@x.com"
	participantChecksReaderPassword = "reader-correct-horse-battery"
)

const participantChecksAPIContract = `contract: bidirekt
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

const participantChecksWebBreakingContract = `contract: bidirekt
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

const participantChecksWebCompatibleContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
            404: ~
`

const participantChecksReviewsContract = `contract: bidirekt
provides:
  rest:
    /reviews:
      get:
        responses:
          200: ~
`

func (this *IntegrationSuite) mustPostForParticipantChecks(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) publishForParticipantChecks(participant, version, content string) {
	this.mustPostForParticipantChecks("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForParticipantChecks(participant, version, environment string) {
	this.mustPostForParticipantChecks("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForParticipantChecks(participant, version string) (checkID int64) {
	this.mustPostForParticipantChecks("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)

	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	return checkID
}

func (this *IntegrationSuite) createForParticipantChecks(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForParticipantChecks("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForParticipantChecks("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) webChecksForParticipantChecks() (compatibleID, breakingID int64) {
	this.createForParticipantChecks([]string{"production", "staging"}, []string{"petstore_api", "petstore_reviews", "petstore_web", "petstore_admin"})
	this.publishForParticipantChecks("petstore_api", "1.4.0", participantChecksAPIContract)
	this.deployForParticipantChecks("petstore_api", "1.4.0", "production")
	this.publishForParticipantChecks("petstore_reviews", "1.0.0", participantChecksReviewsContract)
	this.deployForParticipantChecks("petstore_reviews", "1.0.0", "staging")
	this.publishForParticipantChecks("petstore_web", "2.2.0", participantChecksWebCompatibleContract)
	this.deployForParticipantChecks("petstore_web", "2.2.0", "production")
	this.publishForParticipantChecks("petstore_web", "2.3.0", participantChecksWebBreakingContract)

	compatibleID = this.checkForParticipantChecks("petstore_web", "2.2.0")
	breakingID = this.checkForParticipantChecks("petstore_web", "2.3.0")

	return compatibleID, breakingID
}

func (this *IntegrationSuite) insertChecksForParticipantChecks(participant string, count int) {
	_, err := this.Pool.Exec(context.Background(), `
		INSERT INTO compatibility_checks (participant_id, participant_name, contract_id, version, environment_id, environment_name, deployable, created_at)
		SELECT cv.participant_id, cv.participant_name, cv.contract_id, cv.version, e.id, e.name, true, '2026-01-01T00:00:00Z'
		FROM contract_versions cv
		JOIN participants p ON p.id = cv.participant_id
		CROSS JOIN environments e
		CROSS JOIN generate_series(1, $2)
		WHERE p.name = $1`, participant, count)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) environmentPathForParticipantChecks(name string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))

	return "/environments/" + strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) TestListParticipantChecks_ShowsTheHeaderAndTheParticipantsOwnChecksNewestFirst() {
	compatibleID, breakingID := this.webChecksForParticipantChecks()
	otherID := this.checkForParticipantChecks("petstore_reviews", "1.0.0")
	production := this.environmentPathForParticipantChecks("production")

	status, header, body := this.getPage("/participants/petstore_web/checks", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))

	this.Contains(body, `<nav class="crumbs" aria-label="Breadcrumbs"><a href="/participants">participants</a><span aria-hidden="true">/</span><span aria-current="page">petstore_web</span></nav>`)
	this.Contains(body, `<h1 class="mono">petstore_web</h1>`)
	this.Contains(body, `<p class="sub">Calls 4 participants · called by none · newest published <time`)
	this.Contains(body, `<a href="/participants/petstore_web">Overview <span class="count">2</span></a>`)
	this.Contains(body, `<a href="/participants/petstore_web/versions">Versions <span class="count">2</span></a>`)
	this.Contains(body, `<a href="/participants/petstore_web/deployments">Deployments <span class="count">1</span></a>`)
	this.Contains(body, `<a href="/participants/petstore_web/checks" aria-current="page">Checks <span class="count">2</span></a>`)
	this.NotContains(body, `/relations`)
	this.Contains(body, `<a class="chip" href="/participants/petstore_web/checks?tab=all" aria-current="page">All</a><a class="chip" href="/participants/petstore_web/checks?tab=blocked">Blocked</a>`)

	breakingLink := `<a class="mx-st bad" href="/checks/` + strconv.FormatInt(breakingID, 10) + `">`
	compatibleLink := `<a class="mx-st ok" href="/checks/` + strconv.FormatInt(compatibleID, 10) + `">`
	this.Contains(body, breakingLink)
	this.Contains(body, compatibleLink)
	this.Less(strings.Index(body, breakingLink), strings.Index(body, compatibleLink))
	this.NotContains(body, `href="/checks/`+strconv.FormatInt(otherID, 10)+`"`)
	this.NotContains(body, `>#`)
	this.NotContains(body, `Compared with`)

	this.Contains(body, `Blocked</a><span class="mx-why">breaks <span class="name">petstore_api</span> · needs <span class="name">ghost</span>, <span class="name">petstore_admin</span>, <span class="name">petstore_reviews</span> deployed</span></td>`)
	this.Contains(body, `Can deploy</a></td>`)
	this.Contains(body, `<td><a class="ver" href="/participants/petstore_web/versions/2.3.0">2.3.0</a></td>`)
	this.Contains(body, `<td><a class="badge env" href="`+production+`">production</a></td>`)
	this.Contains(body, `just now</time>`)
	this.Contains(body, `Showing 1–2 of 2`)
}

func (this *IntegrationSuite) TestListParticipantChecks_BlockedTabListsOnlyTheChecksThatSaidNo() {
	compatibleID, breakingID := this.webChecksForParticipantChecks()
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/participants/petstore_web/checks?tab=blocked", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<a class="chip" href="/participants/petstore_web/checks?tab=blocked" aria-current="page">Blocked</a>`)
	this.Contains(body, `href="/checks/`+strconv.FormatInt(breakingID, 10)+`"`)
	this.NotContains(body, `href="/checks/`+strconv.FormatInt(compatibleID, 10)+`"`)
	this.Contains(body, `Showing 1–1 of 1`)
	this.Contains(body, `Checks <span class="count">2</span>`)

	status, _, _ = this.getPage("/participants/petstore_web/checks?tab=ready", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListParticipantChecks_BlockedTabWithoutBlockedChecksSaysSo() {
	this.createForParticipantChecks([]string{"production"}, []string{"petstore_reviews"})
	this.publishForParticipantChecks("petstore_reviews", "1.0.0", participantChecksReviewsContract)
	this.checkForParticipantChecks("petstore_reviews", "1.0.0")

	_, _, body := this.getPage("/participants/petstore_reviews/checks?tab=blocked", this.signInAsAdmin())

	this.Contains(body, `Nothing blocked: no check of <span class="name">petstore_reviews</span> was blocked.`)
	this.NotContains(body, `<table`)
}

func (this *IntegrationSuite) TestListParticipantChecks_CalledByCountsOnlyRunningConsumers() {
	this.webChecksForParticipantChecks()

	status, _, body := this.getPage("/participants/petstore_api/checks", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<p class="sub">Calls none · called by 1 participant · newest published`)
	this.Contains(body, `Checks <span class="count">0</span>`)
}

func (this *IntegrationSuite) TestListParticipantChecks_CheckWithoutAStoredReportStillNamesWhatItBreaks() {
	this.webChecksForParticipantChecks()
	_, err := this.Pool.Exec(context.Background(), `UPDATE compatibility_checks SET report = NULL`)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(context.Background(), `UPDATE compatibility_check_results SET role = NULL`)
	this.Require().NoError(err)

	status, _, body := this.getPage("/participants/petstore_web/checks", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `Blocked</a><span class="mx-why">breaks <span class="name">petstore_api</span> · needs <span class="name">ghost</span>, <span class="name">petstore_admin</span>, <span class="name">petstore_reviews</span> deployed</span>`)
	this.NotContains(body, ` break</`)
	this.NotContains(body, `class="role"`)
}

func (this *IntegrationSuite) TestListParticipantChecks_NeverPublishedShowsThePublishEmptyState() {
	this.createForParticipantChecks(nil, []string{"petstore_admin"})

	status, _, body := this.getPage("/participants/petstore_admin/checks", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<p class="sub">Calls none · called by none · never published</p>`)
	this.Contains(body, `<code class="cmd">bidirekt publish</code>`)
	this.Contains(body, `Checks <span class="count">0</span>`)
	this.NotContains(body, `class="chip"`)
	this.NotContains(body, `<table`)
}

func (this *IntegrationSuite) TestListParticipantChecks_PublishedWithoutChecksShowsTheCanIDeployEmptyState() {
	this.createForParticipantChecks([]string{"production"}, []string{"petstore_reviews"})
	this.publishForParticipantChecks("petstore_reviews", "1.0.0", participantChecksReviewsContract)
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/participants/petstore_reviews/checks", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<code class="cmd">bidirekt can-i-deploy</code>`)
	this.NotContains(body, `<table`)

	status, _, _ = this.getPage("/participants/petstore_reviews/checks?page=2", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListParticipantChecks_PaginatesNewestFirstAndRefusesInvalidPages() {
	this.createForParticipantChecks([]string{"production"}, []string{"petstore_reviews"})
	this.publishForParticipantChecks("petstore_reviews", "1.0.0", participantChecksReviewsContract)
	this.insertChecksForParticipantChecks("petstore_reviews", 26)
	cookie := this.signInAsAdmin()

	status, _, first := this.getPage("/participants/petstore_reviews/checks", cookie)
	this.Require().Equal(http.StatusOK, status, first)
	this.Equal(25, strings.Count(first, `<a class="mx-st ok" href="/checks/`))
	this.Contains(first, `Showing 1–25 of 26`)
	this.Contains(first, `href="/participants/petstore_reviews/checks?page=2" rel="next"`)
	this.Less(strings.Index(first, `href="/checks/26"`), strings.Index(first, `href="/checks/25"`))
	this.NotContains(first, `href="/checks/1"`)
	this.Contains(first, `datetime="2026-01-01T00:00:00Z"`)

	status, _, second := this.getPage("/participants/petstore_reviews/checks?page=2", cookie)
	this.Require().Equal(http.StatusOK, status, second)
	this.Equal(1, strings.Count(second, `<a class="mx-st ok" href="/checks/`))
	this.Contains(second, `href="/checks/1"`)
	this.Contains(second, `Showing 26–26 of 26`)

	for _, page := range []string{"3", "0", "01", "+1", "", "abc"} {
		status, _, _ := this.getPage("/participants/petstore_reviews/checks?page="+page, cookie)
		this.Equal(http.StatusNotFound, status, page)
	}
}

func (this *IntegrationSuite) TestListParticipantChecks_ReadUserSeesThePageWithoutWriteActions() {
	this.webChecksForParticipantChecks()
	this.createActiveUser(participantChecksReaderEmail, model.PermissionRead, participantChecksReaderPassword)

	status, _, body := this.getPage("/participants/petstore_web/checks", this.signInAsUser(participantChecksReaderEmail, participantChecksReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `Blocked</a>`)
	this.NotContains(body, `action="/participants`)
}

func (this *IntegrationSuite) TestListParticipantChecks_SignedOutIsRedirectedToSignIn() {
	this.createForParticipantChecks(nil, []string{"petstore_web"})

	status, header, _ := this.getPage("/participants/petstore_web/checks", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fparticipants%2Fpetstore_web%2Fchecks", header.Get("Location"))
}

func (this *IntegrationSuite) TestListParticipantChecks_UnknownParticipantIsNotFound() {
	status, header, body := this.getPage("/participants/ghost/checks", this.signInAsAdmin())

	this.Equal(http.StatusNotFound, status)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Contains(body, "<h1>No participant named ghost</h1>")
	this.Contains(body, `<a class="btn primary" href="/participants">Back to participants</a>`)
}
