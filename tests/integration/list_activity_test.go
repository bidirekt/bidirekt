package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	activityReaderEmail    = "reader@x.com"
	activityReaderPassword = "reader-correct-horse-battery"
)

const activityAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

const activityWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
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

type activityHistory struct {
	productionID, stagingID string
	canDeployID, blockedID  string
}

func (this *IntegrationSuite) mustPostForActivity(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) deployForActivity(participant, version, environment string) {
	this.mustPostForActivity("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForActivity(participant, version, environment string) string {
	this.mustPostForActivity("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)

	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&id))

	return strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) environmentIDForActivity(environment string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, environment).Scan(&id))

	return strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) historyForActivity() activityHistory {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForActivity("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"petstore_api", "petstore_web"} {
		this.mustPostForActivity("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.mustPostForActivity("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", activityAPIContract}))
	this.mustPostForActivity("/api/contracts", this.publishBody("petstore_api", "1.1.0", contractFragment{"contract.yaml", activityAPIContract}))
	this.mustPostForActivity("/api/contracts", this.publishBody("petstore_web", "2.0.0", contractFragment{"contract.yaml", activityWebContract}))

	this.deployForActivity("petstore_api", "1.0.0", "production")
	history := activityHistory{
		productionID: this.environmentIDForActivity("production"),
		stagingID:    this.environmentIDForActivity("staging"),
		canDeployID:  this.checkForActivity("petstore_api", "1.0.0", "staging"),
		blockedID:    this.checkForActivity("petstore_web", "2.0.0", "production"),
	}
	this.deployForActivity("petstore_web", "2.0.0", "staging")
	this.deployForActivity("petstore_api", "1.1.0", "production")
	this.deployForActivity("petstore_api", "1.0.0", "production")

	_, err := this.Pool.Exec(context.Background(), `
		UPDATE deployments SET deployed_at = now() - interval '5 days'
		WHERE id = (SELECT min(id) FROM deployments)`)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(context.Background(), `UPDATE compatibility_checks SET created_at = now() - interval '1 day' WHERE id = $1`, history.canDeployID)
	this.Require().NoError(err)

	return history
}

func (this *IntegrationSuite) TestListActivity_ShowsEveryPublicationDeploymentAndCheckNewestFirstGroupedByUTCDay() {
	history := this.historyForActivity()

	status, header, body := this.getPage("/activity", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.NotContains(body, `class="crumbs"`)
	this.Contains(body, `<a href="/activity" aria-current="page">Activity</a>`)
	this.Contains(body, `<a href="/">Overview</a>`)
	this.Contains(body, `<h1>Activity</h1>
    <p class="sub">Publications, deployments, checks, decommissions, reactivations, renames and deletions, newest first, by UTC day.</p>`)
	this.Contains(body, `<a class="chip" href="/activity?type=all" aria-current="page">Everything</a><a class="chip" href="/activity?type=publications">Publications</a><a class="chip" href="/activity?type=deployments">Deployments</a><a class="chip" href="/activity?type=checks">Checks</a><a class="chip" href="/activity?type=blocked">Blocked only</a><a class="chip" href="/activity?type=changes">Changes</a>`)
	this.Contains(body, `<a class="chip" href="/activity?type=all" aria-current="page">All environments</a><a class="chip" href="/activity?environment=`+history.stagingID+`&amp;type=all">staging</a><a class="chip" href="/activity?environment=`+history.productionID+`&amp;type=all">production</a>`)
	this.Contains(body, `<th scope="col">When</th>
        <th scope="col">What</th>
        <th scope="col">Participant</th>
        <th scope="col">Environment</th>
        <th scope="col">Detail</th>`)

	fiveDaysAgo := time.Now().UTC().AddDate(0, 0, -5).Format("Jan 2, 2006")
	days := []string{`scope="rowgroup">Today</th>`, `scope="rowgroup">Yesterday</th>`, `scope="rowgroup">` + fiveDaysAgo + `</th>`}
	rows := []string{
		`rolled back: this version already ran here before</td>`,
		`<a class="ver" href="/participants/petstore_api/versions/1.1.0">1.1.0</a>`,
		`<td><a class="name" href="/participants/petstore_web">petstore_web</a> <a class="ver" href="/participants/petstore_web/versions/2.0.0">2.0.0</a></td>
        <td><a class="badge env" href="/environments/` + history.stagingID + `">staging</a></td>`,
		`<a class="mx-st bad" href="/checks/` + history.blockedID + `">`,
		`<a class="mx-st dep" href="/publications/3">`,
		`<a class="mx-st dep" href="/publications/2">`,
		`<a class="mx-st dep" href="/publications/1">`,
		days[1],
		`<a class="mx-st ok" href="/checks/` + history.canDeployID + `">`,
		days[2],
	}
	this.Require().Contains(body, days[0])
	previous := strings.Index(body, days[0])
	for _, row := range rows {
		this.Require().Contains(body, row)
		this.Less(previous, strings.Index(body, row), row)
		previous = strings.Index(body, row)
	}

	this.Equal(9, strings.Count(body, `<td><time`))
	this.Equal(4, strings.Count(body, `<span class="mx-st dep">`))
	this.Equal(1, strings.Count(body, `rolled back: this version already ran here before`))
	this.Contains(body, `Blocked</a></td>`)
	this.Contains(body, `<td class="muted">needs <span class="name">ghost</span> deployed</td>`)
	this.Contains(body, `Can deploy</a></td>`)
	this.Contains(body, `Deployed</span></td>`)
	this.Contains(body, `Published</a></td>`)
	this.Contains(body, `Showing 1–9 of 9`)
}

func (this *IntegrationSuite) TestListActivity_FiltersCombineAndStayAcrossTheOtherFilters() {
	history := this.historyForActivity()
	cookie := this.signInAsAdmin()

	cases := []struct {
		query string
		rows  int
	}{
		{"type=publications", 3},
		{"type=publications&name=web", 1},
		{"type=deployments", 4},
		{"type=checks", 2},
		{"type=blocked", 1},
		{"environment=" + history.stagingID, 2},
		{"name=web", 3},
		{"name=Petstore", 9},
		{"type=checks&environment=" + history.productionID + "&name=web", 1},
	}
	for _, testCase := range cases {
		status, _, body := this.getPage("/activity?"+testCase.query, cookie)
		this.Require().Equal(http.StatusOK, status, testCase.query)
		this.Equal(testCase.rows, strings.Count(body, `<td><time`), testCase.query)
		this.Contains(body, `Showing 1–`+strconv.Itoa(testCase.rows)+` of `+strconv.Itoa(testCase.rows), testCase.query)
	}

	_, _, body := this.getPage("/activity?type=checks&environment="+history.productionID+"&name=web", cookie)
	this.Contains(body, `href="/checks/`+history.blockedID+`"`)
	this.NotContains(body, `href="/checks/`+history.canDeployID+`"`)
	this.Contains(body, `<a class="chip" href="/activity?environment=`+history.productionID+`&amp;name=web&amp;type=checks" aria-current="page">Checks</a>`)
	this.Contains(body, `<a class="chip" href="/activity?environment=`+history.productionID+`&amp;name=web&amp;type=deployments">Deployments</a>`)
	this.Contains(body, `<a class="chip" href="/activity?name=web&amp;type=checks">All environments</a>`)
	this.Contains(body, `<a class="chip" href="/activity?environment=`+history.productionID+`&amp;name=web&amp;type=checks" aria-current="page">production</a>`)
	this.Contains(body, `<input type="hidden" name="type" value="checks">`)
	this.Contains(body, `<input type="hidden" name="environment" value="`+history.productionID+`">`)
	this.Contains(body, `value="web" placeholder="Filter by participant">`)
	this.Contains(body, `class="mx-filter" data-submit-on-change hx-sync="this:replace">`)
	this.NotContains(body, `>Filter</button>`)

	_, _, body = this.getPage("/activity?name=Petstore", cookie)
	this.Contains(body, `value="Petstore" placeholder="Filter by participant">`)
	this.Contains(body, `petstore_api`)

	_, _, body = this.getPage("/activity?type=deployments", cookie)
	this.NotContains(body, `href="/checks/`)
}

func (this *IntegrationSuite) TestListActivity_EmptyTextsNameTheListAndTheFilter() {
	history := this.historyForActivity()
	cookie := this.signInAsAdmin()

	_, _, body := this.getPage("/activity?type=blocked&environment="+history.stagingID, cookie)
	this.Contains(body, `<p>No blocked check in <span class="name">staging</span>.</p>`)
	this.NotContains(body, `<table`)

	_, _, body = this.getPage("/activity?type=deployments&name=zzz", cookie)
	this.Contains(body, `<p>No deployment of a participant matching "zzz".</p>`)

	_, _, body = this.getPage("/activity?type=publications&name=zzz", cookie)
	this.Contains(body, `<p>No publication of a participant matching "zzz".</p>`)

	_, _, body = this.getPage("/activity?type=changes", cookie)
	this.Contains(body, `<p>No change.</p>`)

	_, _, body = this.getPage("/activity?name=zzz", cookie)
	this.Contains(body, `<p>No activity of a participant matching "zzz".</p>`)
}

func (this *IntegrationSuite) TestListActivity_NoActivityYet() {
	this.mustPostForActivity("/api/environments", `{"environment":"production"}`)
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/activity", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<h2 class="h2">No activity yet</h2>
    <p>Publications, deployments and checks show up here as your pipelines record them, and decommissions, reactivations, renames and deletions as the admin makes them.</p>`)
	this.NotContains(body, `<table`)

	status, _, _ = this.getPage("/activity?page=2", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListActivity_EmptyEnvironmentListsEveryEnvironment() {
	history := this.historyForActivity()

	status, _, body := this.getPage("/activity?environment=", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<a class="chip" href="/activity?type=all" aria-current="page">All environments</a><a class="chip" href="/activity?environment=`+history.stagingID+`&amp;type=all">staging</a>`)
}

func (this *IntegrationSuite) TestListActivity_UnknownFiltersAreNotFound() {
	this.mustPostForActivity("/api/environments", `{"environment":"production"}`)
	cookie := this.signInAsAdmin()

	for _, query := range []string{"type=ready", "type=", "type=All", "environment=999999", "environment=0", "environment=01", "environment=abc"} {
		status, header, body := this.getPage("/activity?"+query, cookie)
		this.Equal(http.StatusNotFound, status, query)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), query)
		this.Contains(body, "Not Found", query)
	}
}

func (this *IntegrationSuite) TestListActivity_PaginatesNewestFirstAndKeepsTheFilters() {
	this.mustPostForActivity("/api/environments", `{"environment":"production"}`)
	this.mustPostForActivity("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForActivity("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", activityAPIContract}))
	this.deployForActivity("petstore_api", "1.0.0", "production")
	_, err := this.Pool.Exec(context.Background(), `
		INSERT INTO compatibility_checks (participant_id, participant_name, contract_id, version, environment_id, environment_name, deployable, created_at)
		SELECT cv.participant_id, cv.participant_name, cv.contract_id, cv.version, e.id, e.name, true, '2026-01-01T00:00:00Z'
		FROM contract_versions cv CROSS JOIN environments e CROSS JOIN generate_series(1, 26)`)
	this.Require().NoError(err)
	cookie := this.signInAsAdmin()

	status, _, first := this.getPage("/activity?type=checks", cookie)
	this.Require().Equal(http.StatusOK, status, first)
	this.Equal(25, strings.Count(first, `<a class="mx-st ok" href="/checks/`))
	this.Contains(first, `Showing 1–25 of 26`)
	this.Contains(first, `href="/activity?page=2&amp;type=checks" rel="next"`)
	this.Less(strings.Index(first, `href="/checks/26"`), strings.Index(first, `href="/checks/25"`))
	this.NotContains(first, `href="/checks/1"`)
	this.Equal(1, strings.Count(first, `scope="rowgroup"`))
	this.Contains(first, `scope="rowgroup">Jan 1, 2026</th>`)

	status, _, second := this.getPage("/activity?type=checks&page=2", cookie)
	this.Require().Equal(http.StatusOK, status, second)
	this.Contains(second, `href="/checks/1"`)
	this.Contains(second, `Showing 26–26 of 26`)

	_, _, everything := this.getPage("/activity", cookie)
	this.Contains(everything, `Showing 1–25 of 28`)
	this.Less(strings.Index(everything, `<span class="mx-st dep">`), strings.Index(everything, `href="/checks/26"`))

	for _, page := range []string{"3", "0", "01", "+1", "", "abc"} {
		status, _, _ := this.getPage("/activity?type=checks&page="+page, cookie)
		this.Equal(http.StatusNotFound, status, page)
	}
}

func (this *IntegrationSuite) TestListActivity_ReadUserSeesTheActivity() {
	history := this.historyForActivity()
	this.createActiveUser(activityReaderEmail, model.PermissionRead, activityReaderPassword)

	status, _, body := this.getPage("/activity", this.signInAsUser(activityReaderEmail, activityReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `href="/checks/`+history.blockedID+`"`)
}

func (this *IntegrationSuite) TestListActivity_SignedOutIsRedirectedToSignIn() {
	status, header, _ := this.getPage("/activity", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Factivity", header.Get("Location"))
}
