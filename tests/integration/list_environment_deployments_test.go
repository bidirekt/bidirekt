package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	environmentDeploymentsReaderEmail    = "reader@x.com"
	environmentDeploymentsReaderPassword = "reader-correct-horse-battery"
)

const environmentDeploymentsContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

func (this *IntegrationSuite) mustPostForEnvironmentDeployments(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) createForEnvironmentDeployments(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForEnvironmentDeployments("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForEnvironmentDeployments("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForEnvironmentDeployments(participant, version string) {
	this.mustPostForEnvironmentDeployments("/api/contracts",
		this.publishBody(participant, version, contractFragment{"contract.yaml", environmentDeploymentsContract}))
}

func (this *IntegrationSuite) deployForEnvironmentDeployments(participant, version, environment string) {
	this.mustPostForEnvironmentDeployments("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) pathForEnvironmentDeployments(environment string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, environment).Scan(&id))

	return "/environments/" + strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) productionForEnvironmentDeployments() {
	this.createForEnvironmentDeployments([]string{"production", "staging"}, []string{"petstore_api", "petstore_web"})
	this.publishForEnvironmentDeployments("petstore_api", "1.3.0")
	this.publishForEnvironmentDeployments("petstore_api", "1.4.0")
	this.publishForEnvironmentDeployments("petstore_web", "2.2.0")
	this.deployForEnvironmentDeployments("petstore_api", "1.3.0", "production")
	this.deployForEnvironmentDeployments("petstore_api", "1.4.0", "production")
	this.deployForEnvironmentDeployments("petstore_api", "1.3.0", "production")
	this.deployForEnvironmentDeployments("petstore_web", "2.2.0", "production")
	this.deployForEnvironmentDeployments("petstore_web", "2.2.0", "staging")
}

func (this *IntegrationSuite) TestListEnvironmentDeployments_ShowsTheHeaderAndTheDeploymentsNewestFirst() {
	this.productionForEnvironmentDeployments()
	path := this.pathForEnvironmentDeployments("production")

	status, header, body := this.getPage(path+"/deployments", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))

	this.Contains(body, `<nav class="crumbs" aria-label="Breadcrumbs"><a href="/environments">environments</a><span aria-hidden="true">/</span><span aria-current="page">production</span></nav>`)
	this.Contains(body, `<p class="sub">2 participants running · last deployment <time`)
	this.NotContains(body, `blocked from coming in`)
	this.Contains(body, `<a class="btn" href="`+path+`/rename">Rename</a>`)
	this.Contains(body, `<a href="`+path+`">Running now <span class="count">2</span></a>`)
	this.Contains(body, `<a href="`+path+`/deployments" aria-current="page">Deployments <span class="count">4</span></a>`)
	this.Contains(body, `<a href="`+path+`/checks">Checks <span class="count">0</span></a>`)
	this.Contains(body, `<form method="get" action="`+path+`/deployments" class="mx-filter" data-submit-on-change hx-sync="this:replace">`)
	this.NotContains(body, `>Filter</button>`)

	rows := strings.Split(body, "<tr>")[2:]
	this.Require().Len(rows, 4)
	this.Contains(rows[0], `<td><a class="name" href="/participants/petstore_web">petstore_web</a></td>`)
	this.Contains(rows[0], `<td><a class="ver" href="/participants/petstore_web/versions/2.2.0">2.2.0</a></td>`)
	this.Contains(rows[0], `<td><time`)
	this.Contains(rows[1], `<a class="ver" href="/participants/petstore_api/versions/1.3.0">1.3.0</a><span class="mx-why">`)
	this.Contains(rows[1], ` rolled back: this version already ran here before</span>`)
	this.Contains(rows[2], `<a class="ver" href="/participants/petstore_api/versions/1.4.0">1.4.0</a></td>`)
	this.Contains(rows[3], `<a class="ver" href="/participants/petstore_api/versions/1.3.0">1.3.0</a></td>`)
	this.Equal(1, strings.Count(body, `rolled back: this version already ran here before`))
	this.Contains(body, `Showing 1–4 of 4`)
}

func (this *IntegrationSuite) TestListEnvironmentDeployments_FiltersByParticipantName() {
	this.productionForEnvironmentDeployments()
	path := this.pathForEnvironmentDeployments("production") + "/deployments"
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage(path+"?name=web", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<input class="input" type="search" id="name" name="name" value="web" placeholder="Filter by participant">`)
	this.Contains(body, `>petstore_web</a></td>`)
	this.NotContains(body, `>petstore_api</a></td>`)
	this.Contains(body, `Deployments <span class="count">4</span>`)
	this.Contains(body, `Showing 1–1 of 1`)

	status, _, body = this.getPage(path+"?name=pay", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `No deployment of a participant matching "pay" in <span class="name">production</span>.`)
	this.NotContains(body, `<table`)

	status, _, body = this.getPage(path+"?name=Petstore", cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `value="Petstore" placeholder="Filter by participant">`)
	this.Contains(body, `>petstore_api</a></td>`)
}

func (this *IntegrationSuite) TestListEnvironmentDeployments_NothingDeployedShowsTheRecordDeploymentEmptyState() {
	this.createForEnvironmentDeployments([]string{"qa"}, nil)
	path := this.pathForEnvironmentDeployments("qa") + "/deployments"
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage(path, cookie)

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<p class="sub">0 participants running · nothing deployed yet</p>`)
	this.Contains(body, `No deployment in <span class="name">qa</span> yet.`)
	this.Contains(body, `<code class="cmd">bidirekt record-deployment</code>`)
	this.NotContains(body, `class="mx-filter"`)
	this.NotContains(body, `<table`)

	status, _, _ = this.getPage(path+"?page=2", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListEnvironmentDeployments_PaginatesNewestFirstAndRefusesInvalidPages() {
	this.createForEnvironmentDeployments([]string{"production"}, []string{"petstore_api"})
	this.publishForEnvironmentDeployments("petstore_api", "1.0.0")
	this.deployForEnvironmentDeployments("petstore_api", "1.0.0", "production")
	_, err := this.Pool.Exec(context.Background(), `
		INSERT INTO deployments (participant_id, participant_name, version, environment_id, environment_name, rollback, deployed_at)
		SELECT p.id, p.name, '1.0.' || n, e.id, e.name, false, '2026-01-01T00:00:00Z'::timestamptz + n * interval '1 minute'
		FROM participants p CROSS JOIN environments e CROSS JOIN generate_series(1, 25) n`)
	this.Require().NoError(err)
	path := this.pathForEnvironmentDeployments("production") + "/deployments"
	cookie := this.signInAsAdmin()

	status, _, first := this.getPage(path, cookie)
	this.Require().Equal(http.StatusOK, status, first)
	this.Contains(first, `Showing 1–25 of 26`)
	this.Contains(first, `href="`+path+`?page=2" rel="next"`)
	this.Contains(first, `>1.0.0</a></td>`)
	this.Less(strings.Index(first, `>1.0.25<`), strings.Index(first, `>1.0.24<`))
	this.NotContains(first, `>1.0.1<`)

	status, _, second := this.getPage(path+"?page=2", cookie)
	this.Require().Equal(http.StatusOK, status, second)
	this.Contains(second, `>1.0.1<`)
	this.Contains(second, `Showing 26–26 of 26`)

	for _, page := range []string{"3", "0", "01", "+1", "", "abc"} {
		status, _, _ := this.getPage(path+"?page="+page, cookie)
		this.Equal(http.StatusNotFound, status, page)
	}
}

func (this *IntegrationSuite) TestListEnvironmentDeployments_UnknownOrInvalidIDIsNotFound() {
	this.createForEnvironmentDeployments([]string{"production"}, nil)
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/environments/999999/deployments", cookie)
	this.Equal(http.StatusNotFound, status)
	this.Contains(body, "<h1>No environment with ID 999999</h1>")
	this.Contains(body, `<a class="btn primary" href="/environments">Back to environments</a>`)

	for _, id := range []string{"0", "01", "+1", "-1", "abc"} {
		status, header, body := this.getPage("/environments/"+id+"/deployments", cookie)
		this.Equal(http.StatusNotFound, status, id)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), id)
		this.Contains(body, "Not Found", id)
	}
}

func (this *IntegrationSuite) TestListEnvironmentDeployments_ReadUserSeesThePageWithoutWriteActions() {
	this.productionForEnvironmentDeployments()
	this.createActiveUser(environmentDeploymentsReaderEmail, model.PermissionRead, environmentDeploymentsReaderPassword)

	status, _, body := this.getPage(this.pathForEnvironmentDeployments("production")+"/deployments",
		this.signInAsUser(environmentDeploymentsReaderEmail, environmentDeploymentsReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `>petstore_web</a></td>`)
	this.NotContains(body, `/rename`)
}

func (this *IntegrationSuite) TestListEnvironmentDeployments_SignedOutIsRedirectedToSignIn() {
	this.createForEnvironmentDeployments([]string{"production"}, nil)

	status, header, _ := this.getPage(this.pathForEnvironmentDeployments("production")+"/deployments", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fenvironments%2F1%2Fdeployments", header.Get("Location"))
}
