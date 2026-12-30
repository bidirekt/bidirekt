package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	environmentChecksReaderEmail    = "reader@x.com"
	environmentChecksReaderPassword = "reader-correct-horse-battery"
)

const environmentChecksAPIContract = `contract: bidirekt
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
schemas:
  Pets:
    type: array
    items: { ref: Pet }
  Pet:
    type: object
    properties:
      id: { type: string }
`

const environmentChecksWebBreakingContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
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
      status: { type: string }
`

const environmentChecksWebCompatibleContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
            404: ~
`

func (this *IntegrationSuite) mustPostForEnvironmentChecks(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) createForEnvironmentChecks(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForEnvironmentChecks("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForEnvironmentChecks("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForEnvironmentChecks(participant, version, content string) {
	this.mustPostForEnvironmentChecks("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForEnvironmentChecks(participant, version, environment string) {
	this.mustPostForEnvironmentChecks("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForEnvironmentChecks(participant, version, environment string) (checkID int64) {
	this.mustPostForEnvironmentChecks("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)

	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	return checkID
}

func (this *IntegrationSuite) pathForEnvironmentChecks(environment string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, environment).Scan(&id))

	return "/environments/" + strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) productionForEnvironmentChecks() (compatibleID, breakingID, stagingID int64) {
	this.createForEnvironmentChecks([]string{"production", "staging"}, []string{"petstore_api", "petstore_web"})
	this.publishForEnvironmentChecks("petstore_api", "1.4.0", environmentChecksAPIContract)
	this.deployForEnvironmentChecks("petstore_api", "1.4.0", "production")
	this.publishForEnvironmentChecks("petstore_web", "2.2.0", environmentChecksWebCompatibleContract)
	this.deployForEnvironmentChecks("petstore_web", "2.2.0", "production")
	this.publishForEnvironmentChecks("petstore_web", "2.3.0", environmentChecksWebBreakingContract)

	compatibleID = this.checkForEnvironmentChecks("petstore_api", "1.4.0", "production")
	breakingID = this.checkForEnvironmentChecks("petstore_web", "2.3.0", "production")
	stagingID = this.checkForEnvironmentChecks("petstore_web", "2.3.0", "staging")

	return compatibleID, breakingID, stagingID
}

func (this *IntegrationSuite) TestListEnvironmentChecks_ShowsTheHeaderAndTheChecksAskedHereNewestFirst() {
	compatibleID, breakingID, stagingID := this.productionForEnvironmentChecks()
	path := this.pathForEnvironmentChecks("production")
	environmentID := strings.TrimPrefix(path, "/environments/")

	status, header, body := this.getPage(path+"/checks", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))

	this.Contains(body, `<h1 class="name">production</h1>`)
	this.Contains(body, `<p class="sub">2 participants running · last deployment <time`)
	this.Contains(body, ` · <a href="/compatibility?tab=blocked&amp;environment=`+environmentID+`">1 blocked from coming in</a></p>`)
	this.Contains(body, `<a href="`+path+`">Running now <span class="count">2</span></a>`)
	this.Contains(body, `<a href="`+path+`/deployments">Deployments <span class="count">2</span></a>`)
	this.Contains(body, `<a href="`+path+`/checks" aria-current="page">Checks <span class="count">2</span></a>`)
	this.Contains(body, `<a class="chip" href="`+path+`/checks?tab=all" aria-current="page">All</a><a class="chip" href="`+path+`/checks?tab=blocked">Blocked</a>`)
	this.Contains(body, `<input type="hidden" name="tab" value="all">`)

	breakingLink := `<a class="mx-st bad" href="/checks/` + strconv.FormatInt(breakingID, 10) + `">`
	compatibleLink := `<a class="mx-st ok" href="/checks/` + strconv.FormatInt(compatibleID, 10) + `">`
	this.Contains(body, breakingLink)
	this.Contains(body, compatibleLink)
	this.Less(strings.Index(body, breakingLink), strings.Index(body, compatibleLink))
	this.NotContains(body, `href="/checks/`+strconv.FormatInt(stagingID, 10)+`"`)
	this.NotContains(body, `>#`)
	this.NotContains(body, `Compared with`)

	this.Contains(body, `Blocked</a><span class="mx-why">breaks <span class="name">petstore_api</span> · needs <span class="name">ghost</span> deployed</span></td>`)
	this.Contains(body, `Can deploy</a></td>`)
	this.Contains(body, `<td><a class="name" href="/participants/petstore_web">petstore_web</a></td>`)
	this.Contains(body, `<td><a class="ver" href="/participants/petstore_web/versions/2.3.0">2.3.0</a></td>`)
	this.Contains(body, `<td><time`)
	this.Contains(body, `Showing 1–2 of 2`)
}

func (this *IntegrationSuite) TestListEnvironmentChecks_BlockedTabListsOnlyTheChecksThatSaidNo() {
	compatibleID, breakingID, _ := this.productionForEnvironmentChecks()
	path := this.pathForEnvironmentChecks("production") + "/checks"
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage(path+"?tab=blocked", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<a class="chip" href="`+path+`?tab=blocked" aria-current="page">Blocked</a>`)
	this.Contains(body, `href="/checks/`+strconv.FormatInt(breakingID, 10)+`"`)
	this.NotContains(body, `href="/checks/`+strconv.FormatInt(compatibleID, 10)+`"`)
	this.Contains(body, `Checks <span class="count">2</span>`)
	this.Contains(body, `Showing 1–1 of 1`)

	status, _, _ = this.getPage(path+"?tab=ready", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListEnvironmentChecks_FiltersByParticipantNameAndKeepsItAcrossTabs() {
	this.productionForEnvironmentChecks()
	path := this.pathForEnvironmentChecks("production") + "/checks"
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage(path+"?tab=all&name=api", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `value="api" placeholder="Filter by participant">`)
	this.Contains(body, `class="mx-filter" data-submit-on-change hx-sync="this:replace">`)
	this.NotContains(body, `>Filter</button>`)
	this.Contains(body, `<a class="chip" href="`+path+`?name=api&amp;tab=blocked">Blocked</a>`)
	this.Contains(body, `>petstore_api</a></td>`)
	this.NotContains(body, `>petstore_web</a></td>`)
	this.Contains(body, `Showing 1–1 of 1`)

	status, _, body = this.getPage(path+"?tab=blocked&name=api", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `No blocked check of a participant matching "api" in <span class="name">production</span>.`)
	this.NotContains(body, `<table`)

	status, _, body = this.getPage(path+"?tab=all&name=Petstore", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `value="Petstore" placeholder="Filter by participant">`)
	this.Contains(body, `>petstore_api</a></td>`)
}

func (this *IntegrationSuite) TestListEnvironmentChecks_BlockedTabWithoutBlockedChecksSaysSo() {
	this.createForEnvironmentChecks([]string{"production"}, []string{"petstore_api"})
	this.publishForEnvironmentChecks("petstore_api", "1.4.0", environmentChecksAPIContract)
	this.checkForEnvironmentChecks("petstore_api", "1.4.0", "production")

	_, _, body := this.getPage(this.pathForEnvironmentChecks("production")+"/checks?tab=blocked", this.signInAsAdmin())

	this.Contains(body, `Nothing blocked: no check in <span class="name">production</span> was blocked.`)
	this.NotContains(body, `<table`)
}

func (this *IntegrationSuite) TestListEnvironmentChecks_CheckWithoutAStoredReportStillNamesWhatItBreaks() {
	this.productionForEnvironmentChecks()
	_, err := this.Pool.Exec(context.Background(), `UPDATE compatibility_checks SET report = NULL`)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(context.Background(), `UPDATE compatibility_check_results SET role = NULL`)
	this.Require().NoError(err)

	status, _, body := this.getPage(this.pathForEnvironmentChecks("production")+"/checks", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `Blocked</a><span class="mx-why">breaks <span class="name">petstore_api</span> · needs <span class="name">ghost</span> deployed</span>`)
	this.NotContains(body, `class="role"`)
}

func (this *IntegrationSuite) TestListEnvironmentChecks_NoChecksShowsTheCanIDeployEmptyState() {
	this.createForEnvironmentChecks([]string{"qa"}, nil)
	path := this.pathForEnvironmentChecks("qa") + "/checks"
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage(path, cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<h2 class="h2">No checks yet</h2>`)
	this.Contains(body, `<code class="cmd">bidirekt can-i-deploy</code>`)
	this.NotContains(body, `class="chip"`)
	this.NotContains(body, `class="mx-filter"`)
	this.NotContains(body, `<table`)

	status, _, _ = this.getPage(path+"?page=2", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListEnvironmentChecks_PaginatesNewestFirstAndRefusesInvalidPages() {
	this.createForEnvironmentChecks([]string{"production"}, []string{"petstore_api"})
	this.publishForEnvironmentChecks("petstore_api", "1.4.0", environmentChecksAPIContract)
	_, err := this.Pool.Exec(context.Background(), `
		INSERT INTO compatibility_checks (participant_id, participant_name, contract_id, version, environment_id, environment_name, deployable, created_at)
		SELECT cv.participant_id, cv.participant_name, cv.contract_id, cv.version, e.id, e.name, true, '2026-01-01T00:00:00Z'
		FROM contract_versions cv CROSS JOIN environments e CROSS JOIN generate_series(1, 26)`)
	this.Require().NoError(err)
	path := this.pathForEnvironmentChecks("production") + "/checks"
	cookie := this.signInAsAdmin()

	status, _, first := this.getPage(path, cookie)
	this.Require().Equal(http.StatusOK, status, first)
	this.Equal(25, strings.Count(first, `<a class="mx-st ok" href="/checks/`))
	this.Contains(first, `Showing 1–25 of 26`)
	this.Contains(first, `href="`+path+`?page=2" rel="next"`)
	this.Less(strings.Index(first, `href="/checks/26"`), strings.Index(first, `href="/checks/25"`))
	this.NotContains(first, `href="/checks/1"`)

	status, _, second := this.getPage(path+"?page=2", cookie)
	this.Require().Equal(http.StatusOK, status, second)
	this.Equal(1, strings.Count(second, `<a class="mx-st ok" href="/checks/`))
	this.Contains(second, `href="/checks/1"`)
	this.Contains(second, `Showing 26–26 of 26`)

	for _, page := range []string{"3", "0", "01", "+1", "", "abc"} {
		status, _, _ := this.getPage(path+"?page="+page, cookie)
		this.Equal(http.StatusNotFound, status, page)
	}
}

func (this *IntegrationSuite) TestListEnvironmentChecks_UnknownOrInvalidIDIsNotFound() {
	this.createForEnvironmentChecks([]string{"production"}, nil)
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/environments/999999/checks", cookie)
	this.Equal(http.StatusNotFound, status)
	this.Contains(body, "<h1>No environment with ID 999999</h1>")
	this.Contains(body, `<a class="btn primary" href="/environments">Back to environments</a>`)

	for _, id := range []string{"0", "01", "+1", "-1", "abc"} {
		status, header, body := this.getPage("/environments/"+id+"/checks", cookie)
		this.Equal(http.StatusNotFound, status, id)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), id)
		this.Contains(body, "Not Found", id)
	}
}

func (this *IntegrationSuite) TestListEnvironmentChecks_ReadUserSeesThePageWithoutWriteActions() {
	this.productionForEnvironmentChecks()
	this.createActiveUser(environmentChecksReaderEmail, model.PermissionRead, environmentChecksReaderPassword)

	status, _, body := this.getPage(this.pathForEnvironmentChecks("production")+"/checks",
		this.signInAsUser(environmentChecksReaderEmail, environmentChecksReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `Blocked</a>`)
	this.NotContains(body, `/rename`)
}

func (this *IntegrationSuite) TestListEnvironmentChecks_SignedOutIsRedirectedToSignIn() {
	this.createForEnvironmentChecks([]string{"production"}, nil)

	status, header, _ := this.getPage(this.pathForEnvironmentChecks("production")+"/checks", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fenvironments%2F1%2Fchecks", header.Get("Location"))
}

func (this *IntegrationSuite) TestListEnvironmentChecks_ChecksAreIndexedByEnvironmentNewestFirst() {
	var indexes int
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM pg_indexes WHERE tablename = 'compatibility_checks' AND indexdef LIKE '%(environment_id, created_at DESC)%'`,
	).Scan(&indexes))

	this.Equal(1, indexes)
}
