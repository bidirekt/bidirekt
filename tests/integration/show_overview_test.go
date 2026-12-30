package integration_test

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showOverviewReaderEmail    = "reader@x.com"
	showOverviewReaderPassword = "reader-correct-horse-battery"
	showOverviewOnlyHistory    = `<p class="sub">This broker has history. <a href="/activity">See it in Activity</a></p>`
)

const showOverviewAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

const showOverviewAPIWithoutPetsContract = `contract: bidirekt
provides:
  rest:
    /dogs:
      get:
        responses:
          200: ~
`

const showOverviewConsumerContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
`

var showOverviewFlowEnvironment = regexp.MustCompile(`<div class="flow-env">\s*<a class="badge env" href="/environments/[0-9]+">([a-z0-9_]+)</a>`)

func (this *IntegrationSuite) mustPostForShowOverview(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) createForShowOverview(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForShowOverview("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForShowOverview("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForShowOverview(participant, version, content string) {
	this.mustPostForShowOverview("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForShowOverview(participant, version string, environments ...string) {
	for _, environment := range environments {
		this.mustPostForShowOverview("/api/deployments",
			`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
	}
}

func (this *IntegrationSuite) checkForShowOverview(participant, version, environment string) (checkID string) {
	this.mustPostForShowOverview("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)

	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&id))

	return strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) environmentIDForShowOverview(environment string) string {
	var environmentID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, environment).Scan(&environmentID))

	return strconv.FormatInt(environmentID, 10)
}

func (this *IntegrationSuite) chartOfShowOverview(body, heading string) string {
	start := strings.Index(body, `<h2 class="h2">`+heading+`</h2>`)
	this.Require().NotEqual(-1, start, "no chart %q", heading)
	chart := body[start:]
	end := strings.Index(chart, `</section>`)
	this.Require().NotEqual(-1, end, "chart %q has no end", heading)

	return chart[:end]
}

func (this *IntegrationSuite) blockedProviderForShowOverview() {
	this.createForShowOverview([]string{"dev", "staging", "production"}, []string{"petstore_api", "petstore_web", "petstore_admin", "petstore_docs"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)
	this.deployForShowOverview("petstore_api", "1.0.0", "dev", "staging", "production")
	this.publishForShowOverview("petstore_web", "2.0.0", showOverviewConsumerContract)
	this.deployForShowOverview("petstore_web", "2.0.0", "dev", "staging", "production")
	this.publishForShowOverview("petstore_admin", "1.0.0", showOverviewConsumerContract)
	this.publishForShowOverview("petstore_api", "2.0.0", showOverviewAPIWithoutPetsContract)
	this.deployForShowOverview("petstore_api", "2.0.0", "dev")
}

func (this *IntegrationSuite) TestShowOverview_ShowsTheHeadlineTheFlowTheChartsAndTheCards() {
	this.blockedProviderForShowOverview()
	stagingCheck := this.checkForShowOverview("petstore_api", "2.0.0", "staging")
	productionCheck := this.checkForShowOverview("petstore_api", "2.0.0", "production")
	this.checkForShowOverview("petstore_admin", "1.0.0", "production")
	tenDaysAgo := this.checkForShowOverview("petstore_web", "2.0.0", "dev")
	twentyDaysAgo := this.checkForShowOverview("petstore_web", "2.0.0", "dev")
	_, err := this.Pool.Exec(context.Background(), `UPDATE compatibility_checks SET created_at = now() - interval '10 days' WHERE id = $1`, tenDaysAgo)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(context.Background(), `UPDATE compatibility_checks SET created_at = now() - interval '20 days' WHERE id = $1`, twentyDaysAgo)
	this.Require().NoError(err)

	status, header, body := this.getPage("/", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(body, `<h1>Overview</h1>`)
	this.NotContains(body, `class="statstrip"`)
	this.Contains(body, `<div class="headline bad"><span class="big">1</span><b>newest version can't move on</b>
  <ul class="stuck"><li><a href="/checks/`+stagingCheck+`"><span class="name">petstore_api</span> <span class="ver">2.0.0</span> can't go to <span class="name">staging</span></a> · breaks <span class="name">petstore_web</span></li><li><a href="/checks/`+productionCheck+`"><span class="name">petstore_api</span> <span class="ver">2.0.0</span> can't go to <span class="name">production</span></a> · breaks <span class="name">petstore_web</span></li></ul></div>`)
	this.NotContains(body, `Open in Compatibility`)

	staging := this.environmentIDForShowOverview("staging")
	production := this.environmentIDForShowOverview("production")
	flow := body[strings.Index(body, `<div class="flow">`):strings.Index(body, `<div class="grid2">`)]
	var names []string
	for _, match := range showOverviewFlowEnvironment.FindAllStringSubmatch(flow, -1) {
		names = append(names, match[1])
	}
	this.Equal([]string{"dev", "staging", "production"}, names)
	this.Equal(3, strings.Count(flow, `<span><b class="big">2</b> running</span>`))
	this.Equal(3, strings.Count(flow, `<div class="flow-step">`))
	this.Contains(flow, `<span>Into <span class="name">dev</span>: nothing waiting</span>`)
	this.Contains(flow, `<span>Into <span class="name">staging</span>: <a class="bad" href="/compatibility?tab=blocked&amp;environment=`+staging+`">1 blocked</a></span>`)
	this.Contains(flow, `<span>Into <span class="name">production</span>: <a class="bad" href="/compatibility?tab=blocked&amp;environment=`+production+`">1 blocked</a> · <a class="ready" href="/compatibility?tab=ready&amp;environment=`+production+`">1 can deploy</a></span>`)
	this.NotContains(flow, `tab=ready&amp;environment=`+staging)
	this.Less(strings.Index(flow, `>dev</a>`), strings.Index(flow, `Into <span class="name">staging</span>`))

	today := time.Now().UTC()
	answers := this.chartOfShowOverview(body, "Checks")
	this.Contains(answers, `<span class="muted">last 14 days · 1 can deploy · 3 blocked</span>`)
	this.Contains(answers, `<div class="ticks" aria-hidden="true"><span>4</span><span>2</span><span>0</span></div>`)
	this.Equal(14, strings.Count(answers, `<div class="bar" tabindex="0"`))
	this.Contains(answers, `<div class="bar" tabindex="0" aria-label="`+today.Format("Jan 2")+`: 1 can deploy · 2 blocked"><svg viewBox="0 0 24 140" preserveAspectRatio="none" aria-hidden="true" focusable="false"><path class="yes" d="M0 105 H24 V140 H0 Z"/><path class="no" d="M0 103 V37 Q0 33 4 33 H20 Q24 33 24 37 V103 Z"/></svg><span class="tip" aria-hidden="true"><b>`+today.Format("Jan 2")+`</b> 1 can deploy · 2 blocked</span></div>`)
	this.Equal(14, strings.Count(answers, `<th scope="row">`))
	this.Contains(answers, `<tr><th scope="row">`+today.Format("Jan 2")+`</th><td>1</td><td>2</td></tr>`)
	this.Contains(answers, `<tr><th scope="row">`+today.AddDate(0, 0, -10).Format("Jan 2")+`</th><td>0</td><td>1</td></tr>`)
	this.Contains(answers, `<tr><th scope="row">`+today.AddDate(0, 0, -13).Format("Jan 2")+`</th><td>0</td><td>0</td></tr>`)
	this.NotContains(answers, `>`+today.AddDate(0, 0, -14).Format("Jan 2")+`<`)
	this.Contains(answers, `<details class="chart-table">
      <summary>View as table</summary>`)

	deployments := this.chartOfShowOverview(body, "Deployments")
	this.Contains(deployments, `<span class="muted">last 14 days · 7</span>`)
	this.Contains(deployments, `aria-label="`+today.Format("Jan 2")+`: 7 deployments"`)
	this.Contains(deployments, `<tr><th scope="row">`+today.Format("Jan 2")+`</th><td>7</td></tr>`)

	this.Contains(body, `<h2 class="k">Participants</h2>
    <b class="big">4</b>`)
	this.NotContains(body, `Last 7 days`)
	this.Contains(body, `<h2 class="k">Would be broken</h2>
    <b class="big">1</b>`)
	this.Contains(body, `<p class="overview-foot"><a href="/activity">See all activity</a></p>`)
}

func (this *IntegrationSuite) TestShowOverview_FlowShowsWhatIsBlockedOrReadyToEnterTheFirstEnvironment() {
	this.createForShowOverview([]string{"dev", "staging"}, []string{"petstore_api", "petstore_web", "petstore_admin"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)
	this.deployForShowOverview("petstore_api", "1.0.0", "dev")
	this.publishForShowOverview("petstore_web", "1.0.0", showOverviewConsumerContract)
	this.deployForShowOverview("petstore_web", "1.0.0", "dev")
	this.publishForShowOverview("petstore_admin", "1.0.0", showOverviewConsumerContract)
	this.checkForShowOverview("petstore_admin", "1.0.0", "dev")
	this.publishForShowOverview("petstore_api", "2.0.0", showOverviewAPIWithoutPetsContract)
	devCheck := this.checkForShowOverview("petstore_api", "2.0.0", "dev")

	status, _, body := this.getPage("/", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	dev := this.environmentIDForShowOverview("dev")
	flow := body[strings.Index(body, `<div class="flow">`):strings.Index(body, `<div class="grid2">`)]
	this.Equal(2, strings.Count(flow, `<div class="flow-step">`))
	entry := `<span>Into <span class="name">dev</span>: <a class="bad" href="/compatibility?tab=blocked&amp;environment=` + dev + `">1 blocked</a> · <a class="ready" href="/compatibility?tab=ready&amp;environment=` + dev + `">1 can deploy</a></span>`
	this.Contains(flow, entry)
	this.Less(strings.Index(flow, entry), strings.Index(flow, `>dev</a>`))
	this.Contains(flow, `<span>Into <span class="name">staging</span>: nothing waiting</span>`)
	this.Contains(body, `<ul class="stuck"><li><a href="/checks/`+devCheck+`"><span class="name">petstore_api</span> <span class="ver">2.0.0</span> can't go to <span class="name">dev</span></a> · breaks <span class="name">petstore_web</span></li></ul>`)
}

func (this *IntegrationSuite) TestShowOverview_MoreThanThreeBlockedKeepsTheCountAndTheLinkToBlocked() {
	environments := []string{"dev", "qa", "staging", "production"}
	this.createForShowOverview(environments, []string{"petstore_api", "petstore_web"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)
	this.deployForShowOverview("petstore_api", "1.0.0", environments...)
	this.publishForShowOverview("petstore_web", "1.0.0", showOverviewConsumerContract)
	this.deployForShowOverview("petstore_web", "1.0.0", environments...)
	this.publishForShowOverview("petstore_api", "2.0.0", showOverviewAPIWithoutPetsContract)
	for _, environment := range environments {
		this.checkForShowOverview("petstore_api", "2.0.0", environment)
	}

	_, _, body := this.getPage("/", this.signInAsAdmin())

	this.Contains(body, `<div class="headline bad"><span class="big">1</span><b>newest version can't move on</b><a class="btn" href="/compatibility?tab=blocked">Open in Compatibility</a></div>`)
	this.NotContains(body, `class="stuck"`)
}

func (this *IntegrationSuite) TestShowOverview_WouldBeBrokenCountsEachRunningParticipantOnce() {
	this.blockedProviderForShowOverview()
	this.createForShowOverview(nil, []string{"petstore_shop"})
	this.publishForShowOverview("petstore_shop", "1.0.0", showOverviewConsumerContract)
	this.deployForShowOverview("petstore_shop", "1.0.0", "production")
	this.checkForShowOverview("petstore_api", "2.0.0", "staging")
	this.checkForShowOverview("petstore_api", "2.0.0", "production")

	_, _, body := this.getPage("/", this.signInAsAdmin())

	this.Contains(body, `<h2 class="k">Would be broken</h2>
    <b class="big">2</b>`)
}

func (this *IntegrationSuite) TestShowOverview_WouldBeBrokenSkipsARegisteredProviderNotDeployed() {
	this.createForShowOverview([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)
	this.publishForShowOverview("petstore_web", "1.0.0", showOverviewConsumerContract)
	checkID := this.checkForShowOverview("petstore_web", "1.0.0", "production")
	var deployable bool
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT deployable FROM compatibility_checks WHERE id = $1`, checkID).Scan(&deployable))
	this.Require().False(deployable)

	_, _, body := this.getPage("/", this.signInAsAdmin())

	this.Contains(body, `<h2 class="k">Would be broken</h2>
    <b class="big">0</b>`)
}

func (this *IntegrationSuite) TestShowOverview_EveryNewestVersionCanMoveOn() {
	this.createForShowOverview([]string{"staging", "production"}, []string{"petstore_api"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)
	this.deployForShowOverview("petstore_api", "1.0.0", "staging", "production")

	status, _, body := this.getPage("/", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<div class="headline ok">`)
	this.Contains(body, `<b>Every newest version can move on</b></div>`)
	this.NotContains(body, `/compatibility?tab=`)
	this.Equal(2, strings.Count(body, `: nothing waiting</span>`))
	this.Contains(body, `<h2 class="k">Would be broken</h2>
    <b class="big">0</b>`)
}

func (this *IntegrationSuite) TestShowOverview_NothingPublishedYet() {
	this.createForShowOverview([]string{"production"}, []string{"petstore_api"})

	status, _, body := this.getPage("/", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<div class="headline"><b>Nothing published yet</b>`)
	this.Contains(body, `<span class="muted">last 14 days · 0 can deploy · 0 blocked</span>`)
	this.Contains(body, `<span class="muted">last 14 days · 0</span>`)
	this.Contains(body, `<div class="ticks" aria-hidden="true"><span>2</span><span>1</span><span>0</span></div>`)
	this.NotContains(body, `<path class=`)
	this.NotContains(body, `class="steps"`)
	this.NotContains(body, `class="statstrip"`)
}

func (this *IntegrationSuite) TestShowOverview_FlowFollowsTheConfiguredOrder() {
	this.createForShowOverview([]string{"stagingeu", "staging_us", "staging2"}, []string{"petstore_api"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)

	_, _, body := this.getPage("/", this.signInAsAdmin())

	var names []string
	for _, match := range showOverviewFlowEnvironment.FindAllStringSubmatch(body, -1) {
		names = append(names, match[1])
	}
	this.Equal([]string{"stagingeu", "staging_us", "staging2"}, names)
}

func (this *IntegrationSuite) TestShowOverview_ReadUserSeesTheDashboardWithoutWriteActions() {
	this.createForShowOverview([]string{"production"}, []string{"petstore_api"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)
	this.deployForShowOverview("petstore_api", "1.0.0", "production")
	this.createActiveUser(showOverviewReaderEmail, model.PermissionRead, showOverviewReaderPassword)

	status, _, body := this.getPage("/", this.signInAsUser(showOverviewReaderEmail, showOverviewReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<b>Every newest version can move on</b>`)
	this.NotContains(body, `new-participant`)
	this.NotContains(body, `new-environment`)
	this.NotContains(body, `/rename"`)
}

func (this *IntegrationSuite) TestShowOverview_EmptyBrokerShowsTheCliStepsInOrderAndTheCreateButtons() {
	status, header, body := this.getPage("/", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(body, `<p class="sub">This broker has no data yet.</p>`)
	this.Contains(body, `<div><b>0</b><span>participants · 0 never published</span></div>`)
	this.Contains(body, `<div><b>0</b><span>environments</span></div>`)

	steps := []string{
		`<li><p><a href="/profile/api-keys/new">Create an API key in your Profile</a>, then run <code>bidirekt login</code>.</p></li>`,
		`<code class="cmd">bidirekt create-participant</code>`,
		`<code class="cmd">bidirekt create-environment</code>`,
		`<code class="cmd">bidirekt publish</code>`,
		`<code class="cmd">bidirekt can-i-deploy</code>`,
		`<li><p>Deploy the version with your own pipeline.</p></li>`,
		`<code class="cmd">bidirekt record-deployment</code>`,
	}
	for index, step := range steps {
		this.Require().Contains(body, step)
		if index > 0 {
			this.Less(strings.Index(body, steps[index-1]), strings.Index(body, step), step)
		}
	}

	this.Contains(body, `<a class="btn" href="/participants/new-participant">Create participant</a>`)
	this.Contains(body, `<a class="btn" href="/environments/new-environment">Create environment</a>`)
	this.NotContains(body, `class="headline`)
	this.NotContains(body, `class="flow"`)
	this.NotContains(body, `See all activity`)
	this.NotContains(body, `has history`)
}

func (this *IntegrationSuite) TestShowOverview_OnceTheLastEnvironmentOrTheLastParticipantIsDeletedItKeepsTheStepsAndSaysThereIsHistory() {
	for name, deletion := range map[string]struct{ path, body string }{
		"the last environment": {"/api/delete-environment", `{"id":1}`},
		"the last participant": {"/api/delete-participant", `{"participant":"petstore_api"}`},
	} {
		this.Run(name, func() {
			this.SetupTest()
			this.createForShowOverview([]string{"production"}, []string{"petstore_api"})
			admin := this.signInToApi(suiteAdminEmail, suiteAdminSecret)
			status, _, response := this.postWithToken(deletion.path, admin, deletion.body)
			this.Require().Equal(http.StatusOK, status, response)

			_, _, body := this.getPage("/", this.signInAsAdmin())

			this.Contains(body, showOverviewOnlyHistory)
			this.NotContains(body, `no data yet`)
			this.Contains(body, `class="steps"`)
			this.Contains(body, `<code class="cmd">bidirekt create-participant</code>`)
			status, response = this.get("/api/show-overview")
			this.Equal(http.StatusOK, status)
			this.Contains(response, `"empty":true,"hasHistory":true,`)
		})
	}
}

func (this *IntegrationSuite) TestShowOverview_BrokerWithoutEnvironmentsIsEmptyAndReadSeesNoCreateButtons() {
	this.createForShowOverview(nil, []string{"petstore_api"})
	this.publishForShowOverview("petstore_api", "1.0.0", showOverviewAPIContract)
	this.createActiveUser(showOverviewReaderEmail, model.PermissionRead, showOverviewReaderPassword)

	status, _, body := this.getPage("/", this.signInAsUser(showOverviewReaderEmail, showOverviewReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, showOverviewOnlyHistory)
	this.NotContains(body, `no data yet`)
	this.Contains(body, `<div><b>1</b><span>participant · 0 never published</span></div>`)
	this.Contains(body, `<div><b>1</b><span>version published</span></div>`)
	this.Contains(body, `<code class="cmd">bidirekt create-environment</code>`)
	this.NotContains(body, `href="/participants/new-participant"`)
	this.NotContains(body, `href="/environments/new-environment"`)
	this.NotContains(body, `Prefer the UI for setup?`)
}

func (this *IntegrationSuite) TestShowOverview_BrokerWithoutParticipantsIsEmpty() {
	this.createForShowOverview([]string{"production"}, nil)

	_, _, body := this.getPage("/", this.signInAsAdmin())

	this.Contains(body, `<p class="sub">This broker has no data yet.</p>`)
	this.Contains(body, `<div><b>1</b><span>environment</span></div>`)
	this.Contains(body, `class="steps"`)
}

func (this *IntegrationSuite) TestShowOverview_SignedOutIsRedirectedToSignIn() {
	status, header, _ := this.getPage("/", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2F", header.Get("Location"))
}

func (this *IntegrationSuite) TestShowOverview_IndexesExist() {
	indexes := []struct{ table, definition string }{
		{"compatibility_checks", "%USING btree (participant_id, environment_id, created_at DESC, id DESC)"},
		{"compatibility_checks", "%USING btree (created_at DESC)"},
		{"deployments", "%USING btree (deployed_at DESC)"},
	}
	for _, index := range indexes {
		var count int
		this.Require().NoError(this.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_indexes WHERE tablename = $1 AND indexdef LIKE $2`, index.table, index.definition,
		).Scan(&count))
		this.Equal(1, count, index.definition)
	}
}

func (this *IntegrationSuite) TestLatestContractVersions_JoinOnAParticipantScansOnlyItsVersions() {
	var plan string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `
		EXPLAIN (FORMAT JSON)
		SELECT p.id, lv.version
		FROM participants p
		LEFT JOIN latest_contract_versions lv ON lv.participant_id = p.id
		WHERE p.name = $1
	`, "petstore_api").Scan(&plan))

	this.Contains(plan, `"Relation Name": "contract_versions"`)
	this.NotContains(plan, `"Node Type": "Unique"`)
}
