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
	showCompatibilityReaderEmail    = "reader@x.com"
	showCompatibilityReaderPassword = "reader-correct-horse-battery"
)

const showCompatibilityAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
    /pets/*:
      get:
        responses:
          200: ~
          404: ~
`

const showCompatibilityAPIRemovedContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
consumes:
  petstore_reviews:
    rest:
      /reviews:
        get:
          responses:
            200: ~
`

const showCompatibilityWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
            404: ~
`

const showCompatibilityAdminContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
`

const showCompatibilityReviewsContract = `contract: bidirekt
provides:
  rest:
    /reviews:
      get:
        responses:
          200: ~
`

const (
	showCompatibilityCross = `<svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M4 4l8 8M12 4l-8 8"/></svg>`
	showCompatibilityTick  = `<svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M3 8.5l3 3 7-7"/></svg>`
)

var (
	showCompatibilityRowName    = regexp.MustCompile(`<span class="sr">(?:Show|Hide) what [a-z0-9_]+ was checked against</span></a><a class="name" href="/participants/[a-z0-9_]+">([a-z0-9_]+)</a>`)
	showCompatibilityColumnName = regexp.MustCompile(`<th scope="col"><a class="badge env" href="/environments/[0-9]+">([a-z0-9_]+)</a></th>`)
)

type showCompatibilityMatrix struct {
	stagingID, productionID      string
	blockedID, readyID, upToDate string
}

func (this *IntegrationSuite) mustPostForShowCompatibility(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) createForShowCompatibility(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForShowCompatibility("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForShowCompatibility("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForShowCompatibility(participant, version, content string) {
	this.mustPostForShowCompatibility("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForShowCompatibility(participant, version, environment string) {
	this.mustPostForShowCompatibility("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForShowCompatibility(participant, version, environment string) (checkID string) {
	this.mustPostForShowCompatibility("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)

	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&id))

	return strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) environmentIDForShowCompatibility(name string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))

	return strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) matrixForShowCompatibility() showCompatibilityMatrix {
	this.createForShowCompatibility([]string{"staging", "production"},
		[]string{"petstore_web", "petstore_api", "petstore_admin", "petstore_reviews", "petstore_orders"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)
	this.publishForShowCompatibility("petstore_api", "1.5.0", showCompatibilityAPIRemovedContract)
	this.publishForShowCompatibility("petstore_web", "2.2.0", showCompatibilityWebContract)
	this.publishForShowCompatibility("petstore_admin", "3.0.0", showCompatibilityAdminContract)
	this.publishForShowCompatibility("petstore_reviews", "1.0.0", showCompatibilityReviewsContract)
	this.deployForShowCompatibility("petstore_api", "1.4.0", "production")
	this.deployForShowCompatibility("petstore_web", "2.2.0", "production")
	this.deployForShowCompatibility("petstore_admin", "3.0.0", "production")
	this.deployForShowCompatibility("petstore_reviews", "1.0.0", "staging")

	return showCompatibilityMatrix{
		stagingID:    this.environmentIDForShowCompatibility("staging"),
		productionID: this.environmentIDForShowCompatibility("production"),
		blockedID:    this.checkForShowCompatibility("petstore_api", "1.5.0", "production"),
		readyID:      this.checkForShowCompatibility("petstore_api", "1.5.0", "staging"),
		upToDate:     this.checkForShowCompatibility("petstore_reviews", "1.0.0", "staging"),
	}
}

func (this *IntegrationSuite) rowNamesForShowCompatibility(body string) []string {
	var names []string
	for _, match := range showCompatibilityRowName.FindAllStringSubmatch(body, -1) {
		names = append(names, match[1])
	}

	return names
}

func (this *IntegrationSuite) TestShowCompatibility_AllListsEveryPublishedParticipantByName() {
	matrix := this.matrixForShowCompatibility()

	status, header, body := this.getPage("/compatibility?tab=all", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(body, `<a href="/compatibility" aria-current="page">Compatibility</a>`)
	this.Equal([]string{"petstore_admin", "petstore_api", "petstore_reviews", "petstore_web"}, this.rowNamesForShowCompatibility(body))
	this.NotContains(body, `petstore_orders`)
	this.Contains(body, `<th scope="col">Participant</th>`)
	this.Contains(body, `<th scope="col">Newest</th>`)
	this.Contains(body, `<th scope="col"><a class="badge env" href="/environments/`+matrix.stagingID+`">staging</a></th>`)
	this.Contains(body, `<a class="name" href="/participants/petstore_api">petstore_api</a></span></th>
        <td><a class="ver" href="/participants/petstore_api/versions/1.5.0">1.5.0</a></td>`)
	this.Contains(body, `<span>Showing 1–4 of 4</span>`)
	this.NotContains(body, `class="scroll"`)
	this.NotContains(body, `<select class="select" id="participant"`)
}

func (this *IntegrationSuite) TestShowCompatibility_CellsSayTheStateWhyAndWhenChecked() {
	matrix := this.matrixForShowCompatibility()

	_, _, body := this.getPage("/compatibility?tab=all", this.signInAsAdmin())

	this.Regexp(`<td><a class="mx-st bad" href="/checks/`+matrix.blockedID+`"><svg[^>]*><path[^>]*/></svg>Blocked</a><span class="mx-why">breaks <b class="name">petstore_web</b> · needs <b class="name">petstore_reviews</b> deployed</span><span class="mx-why">running <span class="ver">1.4.0</span> · checked <time class="time" datetime="`, body)
	this.Regexp(`<td><a class="mx-st ready" href="/checks/`+matrix.readyID+`"><svg.*?</svg>Can deploy</a><span class="mx-why">not deployed · checked <time class="time" datetime="`, body)
	this.Regexp(`<td><a class="mx-st ok" href="/checks/`+matrix.upToDate+`"><svg.*?</svg>Deployed</a><span class="mx-why">running <span class="ver">1.0.0</span> · checked <time class="time" datetime="`, body)
	this.Regexp(`<td><span class="mx-st ok"><svg.*?</svg>Deployed</span><span class="mx-why">running <span class="ver">2.2.0</span></span></td>`, body)
	this.Regexp(`<td><span class="mx-st none"><svg.*?</svg>Not checked yet</span><span class="mx-why">not deployed</span></td>`, body)
	this.NotContains(body, `#`+matrix.blockedID)
	this.Contains(body, `<dl class="mx-key" aria-label="What a cell says">`)
	this.Contains(body, `Not checked yet</span></dt><dd>never checked there</dd>`)
}

func (this *IntegrationSuite) TestShowCompatibility_BlockedOnlyByANotDeployedProviderSaysItNeedsItDeployed() {
	this.createForShowCompatibility([]string{"staging"}, []string{"petstore_api", "petstore_web"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)
	this.publishForShowCompatibility("petstore_web", "2.2.0", showCompatibilityWebContract)
	checkID := this.checkForShowCompatibility("petstore_web", "2.2.0", "staging")

	_, _, body := this.getPage("/compatibility?tab=all", this.signInAsAdmin())

	this.Contains(body, `<a class="mx-st bad" href="/checks/`+checkID+`">`)
	this.Contains(body, `Blocked</a><span class="mx-why">needs <b class="name">petstore_api</b> deployed</span><span class="mx-why">not deployed · checked <time`)
	this.NotContains(body, `breaks <b class="name">petstore_api</b>`)
}

func (this *IntegrationSuite) TestShowCompatibility_NeedsAttentionIsTheDefaultTabAndEveryTabHasItsCount() {
	this.matrixForShowCompatibility()

	_, _, body := this.getPage("/compatibility", this.signInAsAdmin())

	this.Contains(body, `<a href="/compatibility?tab=attention" aria-current="page">Needs attention <span class="count">1</span></a>`)
	this.Contains(body, `<a href="/compatibility?tab=blocked">Blocked <span class="count">1</span></a>`)
	this.Contains(body, `<a href="/compatibility?tab=ready">Can deploy <span class="count">1</span></a>`)
	this.Contains(body, `<a href="/compatibility?tab=all">All <span class="count">4</span></a>`)
	this.Equal([]string{"petstore_api"}, this.rowNamesForShowCompatibility(body))

	for tab, names := range map[string][]string{"blocked": {"petstore_api"}, "ready": {"petstore_api"}} {
		_, _, tabBody := this.getPage("/compatibility?tab="+tab, this.signInAsAdmin())
		this.Equal(names, this.rowNamesForShowCompatibility(tabBody), tab)
		this.Contains(tabBody, `<a href="/compatibility?tab=`+tab+`" aria-current="page">`, tab)
	}
}

func (this *IntegrationSuite) TestShowCompatibility_EnvironmentFilterNarrowsTheTabsToItsCells() {
	matrix := this.matrixForShowCompatibility()
	cookie := this.signInAsAdmin()

	status, _, staging := this.getPage("/compatibility?tab=blocked&environment="+matrix.stagingID, cookie)
	this.Require().Equal(http.StatusOK, status, staging)
	this.Contains(staging, `<a href="/compatibility?environment=`+matrix.stagingID+`&amp;tab=blocked" aria-current="page">Blocked <span class="count">0</span></a>`)
	this.Contains(staging, `<a href="/compatibility?environment=`+matrix.stagingID+`&amp;tab=ready">Can deploy <span class="count">1</span></a>`)
	this.Contains(staging, `<option value="`+matrix.stagingID+`" selected>staging</option>`)
	this.Contains(staging, `<p>No participant is blocked in staging.</p>`)
	this.Empty(this.rowNamesForShowCompatibility(staging))

	_, _, production := this.getPage("/compatibility?tab=blocked&environment="+matrix.productionID, cookie)
	this.Equal([]string{"petstore_api"}, this.rowNamesForShowCompatibility(production))
	this.Contains(production, `Can deploy <span class="count">0</span>`)

	_, _, all := this.getPage("/compatibility?tab=blocked&environment=", cookie)
	this.Equal([]string{"petstore_api"}, this.rowNamesForShowCompatibility(all))
	this.Contains(all, `<option value="">All environments</option>`)
	this.NotContains(all, ` selected>`)
}

func (this *IntegrationSuite) TestShowCompatibility_EnvironmentFilterShowsOnlyThatEnvironmentsColumn() {
	matrix := this.matrixForShowCompatibility()

	status, _, body := this.getPage("/compatibility?tab=all&environment="+matrix.productionID+"&open=petstore_api", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	var columns []string
	for _, match := range showCompatibilityColumnName.FindAllStringSubmatch(body, -1) {
		columns = append(columns, match[1])
	}
	this.Equal([]string{"production"}, columns)
	this.Contains(body, `<option value="`+matrix.stagingID+`">staging</option>`)
	this.Contains(body, `href="/checks/`+matrix.blockedID+`"`)
	this.NotContains(body, `href="/checks/`+matrix.readyID+`"`)
	this.NotContains(body, `href="/checks/`+matrix.upToDate+`"`)
	this.Contains(body, `<tr class="mx-nbh"><td colspan="3">Checked against</td></tr>`)
}

func (this *IntegrationSuite) TestShowCompatibility_NameFilterKeepsTheTabAndTheEnvironment() {
	matrix := this.matrixForShowCompatibility()
	cookie := this.signInAsAdmin()

	_, _, body := this.getPage("/compatibility?tab=all&environment="+matrix.productionID+"&name=WEB", cookie)

	this.Equal([]string{"petstore_web"}, this.rowNamesForShowCompatibility(body))
	this.Contains(body, `<form method="get" action="/compatibility" class="mx-filter" data-submit-on-change hx-sync="this:replace">`)
	this.NotContains(body, `>Filter</button>`)
	this.Contains(body, `<input type="hidden" name="tab" value="all">`)
	this.Contains(body, `<input class="input" type="search" id="name" name="name" value="WEB" placeholder="Filter by name">`)
	this.Contains(body, `<a href="/compatibility?environment=`+matrix.productionID+`&amp;name=WEB&amp;tab=attention">Needs attention <span class="count">0</span></a>`)
	this.Contains(body, `All <span class="count">1</span>`)

	_, _, attention := this.getPage("/compatibility?name=web", cookie)
	this.Contains(attention, `<p>No participant matching &#34;web&#34; needs attention.</p>`)

	_, _, ghost := this.getPage("/compatibility?tab=all&name=ghost", cookie)
	this.Contains(ghost, `<p>No participant matches &#34;ghost&#34;.</p>`)
	this.NotContains(ghost, `<table`)
}

func (this *IntegrationSuite) TestShowCompatibility_NothingNeedsAttentionSaysSo() {
	this.createForShowCompatibility([]string{"production"}, []string{"petstore_api"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)

	_, _, body := this.getPage("/compatibility", this.signInAsAdmin())

	this.Contains(body, `<p>Nothing needs attention: every newest version is deployed or not checked yet.</p>`)
	this.Contains(body, `All <span class="count">1</span>`)
	this.NotContains(body, `<table`)
}

func (this *IntegrationSuite) TestShowCompatibility_OpenRowListsWhatTheNewestWasCheckedAgainst() {
	matrix := this.matrixForShowCompatibility()

	_, _, body := this.getPage("/compatibility?tab=all&open=petstore_api", this.signInAsAdmin())

	this.Equal(1, strings.Count(body, `<tr class="mx-nbh">`))
	this.Contains(body, `<tr class="mx-row open">`)
	this.Contains(body, `<a class="mx-tog" href="/compatibility?tab=all">`)
	this.Contains(body, `<span class="sr">Hide what petstore_api was checked against</span>`)
	this.Contains(body, `<a class="mx-tog" href="/compatibility?open=petstore_web&amp;tab=all">`)
	this.Contains(body, `<span class="sr">Show what petstore_web was checked against</span>`)
	this.NotContains(body, `aria-expanded`)
	this.Contains(body, `<tr class="mx-nbh"><td colspan="4">Checked against</td></tr>`)

	opened := body[strings.Index(body, `<tr class="mx-nbh">`):strings.Index(body, `<span class="sr">Show what petstore_reviews was checked against</span></a><a class="name" href="/participants/petstore_reviews">`)]
	this.Contains(opened, `<span class="mx-pn"><span class="role">CONSUMER</span><a class="name" href="/participants/petstore_web">petstore_web</a></span></th>
        <td></td><td><a class="mx-pv bad" href="/checks/`+matrix.blockedID+`">`+showCompatibilityCross+`1 break</a></td>`)
	this.Contains(opened, `<span class="mx-pn"><span class="role">CONSUMER</span><a class="name" href="/participants/petstore_admin">petstore_admin</a></span></th>
        <td></td><td><a class="mx-pv ok" href="/checks/`+matrix.blockedID+`">`+showCompatibilityTick+`Can deploy</a></td>`)
	this.Contains(opened, `<span class="role">PROVIDER</span><a class="name" href="/participants/petstore_reviews">petstore_reviews</a></span></th>
        <td><a class="mx-pv ok" href="/checks/`+matrix.readyID+`">`+showCompatibilityTick+`Can deploy</a></td>`)
	this.Less(strings.Index(opened, `petstore_admin`), strings.Index(opened, `petstore_reviews`))
	this.Less(strings.Index(opened, `petstore_reviews`), strings.Index(opened, `petstore_web`))
	this.NotContains(opened, `not checked`)
}

func (this *IntegrationSuite) TestShowCompatibility_OpenRowListsEveryEnvironmentItWasComparedIn() {
	this.createForShowCompatibility([]string{"staging", "production", "sandbox"}, []string{"petstore_api", "petstore_web"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)
	this.publishForShowCompatibility("petstore_web", "2.2.0", showCompatibilityWebContract)
	this.deployForShowCompatibility("petstore_web", "2.2.0", "production")
	comparedID := this.checkForShowCompatibility("petstore_api", "1.4.0", "production")
	this.checkForShowCompatibility("petstore_api", "1.4.0", "sandbox")

	_, _, body := this.getPage("/compatibility?tab=all&open=petstore_api", this.signInAsAdmin())

	opened := body[strings.Index(body, `<tr class="mx-nbh">`):]
	this.Contains(opened, `<a class="name" href="/participants/petstore_web">petstore_web</a></span></th>
        <td></td><td><a class="mx-pv ok" href="/checks/`+comparedID+`">`+showCompatibilityTick+`Can deploy</a></td><td></td>`)
	this.Contains(opened, `<tr class="mx-nb"><td colspan="5"><span class="muted">nothing deployed in <b class="name">sandbox</b> to compare with</span></td></tr>`)
	this.NotContains(opened, `not checked`)
	this.NotContains(opened, `No check of 1.4.0 yet.`)
}

func (this *IntegrationSuite) TestShowCompatibility_OpenRowWithoutChecksSaysSo() {
	this.createForShowCompatibility([]string{"production"}, []string{"petstore_api"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)

	_, _, body := this.getPage("/compatibility?tab=all&open=petstore_api", this.signInAsAdmin())

	this.Contains(body, `<tr class="mx-nb"><td colspan="3"><span class="muted">No check of 1.4.0 yet.</span></td></tr>`)
}

func (this *IntegrationSuite) TestShowCompatibility_OpenRowCheckedAgainstAnEmptyEnvironmentSaysNothingWasDeployedThere() {
	this.createForShowCompatibility([]string{"staging"}, []string{"petstore_api"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)
	checkID := this.checkForShowCompatibility("petstore_api", "1.4.0", "staging")

	_, _, body := this.getPage("/compatibility?tab=all&open=petstore_api", this.signInAsAdmin())

	this.Contains(body, `<a class="mx-st ready" href="/checks/`+checkID+`">`)
	this.Contains(body, `<tr class="mx-nb"><td colspan="3"><span class="muted">nothing deployed in <b class="name">staging</b> to compare with</span></td></tr>`)
	this.NotContains(body, `No check of 1.4.0 yet.`)
}

func (this *IntegrationSuite) TestShowCompatibility_CheckWithoutReportShowsNotCompatibleWithoutCountOrRole() {
	this.createForShowCompatibility([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)
	_, err := this.Pool.Exec(context.Background(), `
		WITH c AS (
			INSERT INTO compatibility_checks (participant_id, participant_name, contract_id, version, environment_id, environment_name, deployable)
			SELECT cv.participant_id, cv.participant_name, cv.contract_id, cv.version, e.id, e.name, false
			FROM contract_versions cv CROSS JOIN environments e
			RETURNING id
		)
		INSERT INTO compatibility_check_results (check_id, counterpart_name, counterpart_participant_id, counterpart_version, deployable, role)
		SELECT c.id, 'petstore_web', p.id, '2.2.0', false, 'consumer' FROM c CROSS JOIN participants p WHERE p.name = 'petstore_web'`)
	this.Require().NoError(err)

	_, _, body := this.getPage("/compatibility?open=petstore_api", this.signInAsAdmin())

	this.Contains(body, `Blocked</a><span class="mx-why">breaks <b class="name">petstore_web</b></span><span class="mx-why">not deployed · checked `)
	this.Contains(body, `<span class="mx-pn"><a class="name" href="/participants/petstore_web">petstore_web</a></span></th>`)
	this.Regexp(`<a class="mx-pv bad" href="/checks/[0-9]+"><svg[^>]*><path[^>]*/></svg>Blocked</a>`, body)
	this.NotContains(body, `class="role"`)
	this.NotContains(body, `break</a>`)
	this.NotContains(body, `breaks</a>`)
}

func (this *IntegrationSuite) TestShowCompatibility_ShowsOnlyTheLatestCheckPerEnvironment() {
	this.createForShowCompatibility([]string{"staging"}, []string{"petstore_api"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)
	olderID := this.checkForShowCompatibility("petstore_api", "1.4.0", "staging")
	latestID := this.checkForShowCompatibility("petstore_api", "1.4.0", "staging")

	_, _, body := this.getPage("/compatibility?open=petstore_api", this.signInAsAdmin())

	this.Contains(body, `href="/checks/`+latestID+`"`)
	this.NotContains(body, `href="/checks/`+olderID+`"`)
}

func (this *IntegrationSuite) TestShowCompatibility_PagesTwentyFiveParticipantsAtATime() {
	this.createForShowCompatibility([]string{"production"}, []string{"petstore_api"})
	this.publishForShowCompatibility("petstore_api", "1", showCompatibilityAPIContract)
	_, err := this.Pool.Exec(context.Background(), `
		WITH p AS (
			INSERT INTO participants (name) SELECT 'petstore_' || lpad(g::text, 2, '0') FROM generate_series(1, 26) g RETURNING id, name
		)
		INSERT INTO contract_versions (participant_id, participant_name, version, contract_id, contract_content)
		SELECT p.id, p.name, cv.version, cv.contract_id, cv.contract_content FROM p CROSS JOIN contract_versions cv`)
	this.Require().NoError(err)
	cookie := this.signInAsAdmin()

	status, _, first := this.getPage("/compatibility?tab=all", cookie)
	this.Require().Equal(http.StatusOK, status, first)
	this.Len(this.rowNamesForShowCompatibility(first), 25)
	this.Equal("petstore_01", this.rowNamesForShowCompatibility(first)[0])
	this.Contains(first, `<span>Showing 1–25 of 27</span>`)
	this.Contains(first, `<span aria-current="page">1</span>`)
	this.Contains(first, `href="/compatibility?page=2&amp;tab=all" rel="next"`)

	status, _, second := this.getPage("/compatibility?tab=all&page=2", cookie)
	this.Require().Equal(http.StatusOK, status, second)
	this.Equal([]string{"petstore_26", "petstore_api"}, this.rowNamesForShowCompatibility(second))
	this.Contains(second, `<a href="/compatibility?tab=all" aria-current="page">All <span class="count">27</span></a>`)

	for _, query := range []string{"page=3", "page=0", "page=01", "page=+1", "page=", "page=abc"} {
		status, _, _ := this.getPage("/compatibility?tab=all&"+query, cookie)
		this.Equal(http.StatusNotFound, status, query)
	}
}

func (this *IntegrationSuite) TestShowCompatibility_UnknownTabOrEnvironmentIsNotFound() {
	this.createForShowCompatibility([]string{"production"}, []string{"petstore_api"})
	cookie := this.signInAsAdmin()

	for _, query := range []string{"?tab=", "?tab=ALL", "?tab=never-published", "?environment=999999", "?environment=0", "?environment=abc"} {
		status, header, body := this.getPage("/compatibility"+query, cookie)
		this.Equal(http.StatusNotFound, status, query)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), query)
		this.Contains(body, "Not Found", query)
	}
}

func (this *IntegrationSuite) TestShowCompatibility_NoEnvironmentsAsksToCreateOne() {
	this.createForShowCompatibility(nil, []string{"petstore_api"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)

	status, _, body := this.getPage("/compatibility", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<h2 class="h2">No environments yet</h2>`)
	this.Contains(body, `<code class="cmd">bidirekt create-environment</code>`)
	this.NotContains(body, `<table`)
	this.NotContains(body, `class="tabs"`)
}

func (this *IntegrationSuite) TestShowCompatibility_NothingPublishedAsksToPublish() {
	this.createForShowCompatibility([]string{"production"}, []string{"petstore_admin"})

	status, _, body := this.getPage("/compatibility", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<h2 class="h2">Nothing published yet</h2>`)
	this.Contains(body, `<code class="cmd">bidirekt publish</code>`)
	this.NotContains(body, `<table`)

	status, _, _ = this.getPage("/compatibility?page=2", this.signInAsAdmin())
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestShowCompatibility_EnvironmentColumnsInConfiguredOrder() {
	this.createForShowCompatibility([]string{"stagingeu", "staging_us", "staging2"}, []string{"petstore_api"})
	this.publishForShowCompatibility("petstore_api", "1.4.0", showCompatibilityAPIContract)

	_, _, body := this.getPage("/compatibility?tab=all", this.signInAsAdmin())

	var names []string
	for _, match := range showCompatibilityColumnName.FindAllStringSubmatch(body, -1) {
		names = append(names, match[1])
	}
	this.Equal([]string{"stagingeu", "staging_us", "staging2"}, names)
	this.Equal(3, strings.Count(body, `<td><span class="mx-st none">`))
}

func (this *IntegrationSuite) TestShowCompatibility_ReadUserSeesThePageWithoutWriteActions() {
	this.matrixForShowCompatibility()
	this.createActiveUser(showCompatibilityReaderEmail, model.PermissionRead, showCompatibilityReaderPassword)

	status, _, body := this.getPage("/compatibility",
		this.signInAsUser(showCompatibilityReaderEmail, showCompatibilityReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `Blocked</a>`)
	this.Equal(1, strings.Count(body, `method="post"`))
	this.Contains(body, `<form method="post" action="/sign-out">`)
}

func (this *IntegrationSuite) TestShowCompatibility_SignedOutIsRedirectedToSignIn() {
	status, header, _ := this.getPage("/compatibility", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fcompatibility", header.Get("Location"))
}
