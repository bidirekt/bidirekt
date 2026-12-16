package integration_test

import (
	"context"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showCheckReaderEmail    = "reader@x.com"
	showCheckReaderPassword = "reader-correct-horse-battery"
)

const showCheckAPIv1Contract = `contract: bidirekt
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

const showCheckWebConsumerContract = `contract: bidirekt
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

const showCheckReviewsContract = `contract: bidirekt
provides:
  rest:
    /reviews:
      get:
        responses:
          200: ~
`

const showCheckWebDeployedContract = `contract: bidirekt
provides:
  rest:
    /config:
      get:
        responses:
          200: ~
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
            404: ~
      /pets/*/adopt:
        post:
          responses:
            204: ~
`

const showCheckReviewsConsumerContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: ~
`

const showCheckAPIv2Contract = `contract: bidirekt
provides:
  rest:
    /pets/*:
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

const (
	showCheckChevron   = `<span class="chev"><svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M6 3.5l4.5 4.5-4.5 4.5"/></svg></span>`
	showCheckCross     = `<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M4 4l8 8M12 4l-8 8"/></svg>`
	showCheckTick      = `<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M3 8.5l3 3 7-7"/></svg>`
	showCheckNotStored = `Why it broke wasn't stored for this check. Run can-i-deploy again to see it.`
)

var (
	showCheckSummary  = regexp.MustCompile(`(?s)<summary>(.*?)</summary>`)
	showCheckBlockTag = regexp.MustCompile(`</?(p|div|li|ul|summary|details|section|nav|h1|h2)\b[^>]*>`)
	showCheckTag      = regexp.MustCompile(`<[^>]*>`)
)

func showCheckLines(body string) []string {
	text := html.UnescapeString(showCheckTag.ReplaceAllString(showCheckBlockTag.ReplaceAllString(body, "\n"), ""))
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func (this *IntegrationSuite) mustPostForShowCheck(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) publishForShowCheck(participant, version, content string) {
	this.mustPostForShowCheck("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForShowCheck(participant, version, environment string) {
	this.mustPostForShowCheck("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForShowCheck(participant, version string) (checkPath string) {
	this.mustPostForShowCheck("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)

	var checkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	return "/checks/" + strconv.FormatInt(checkID, 10)
}

func (this *IntegrationSuite) createForShowCheck(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForShowCheck("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForShowCheck("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) consumerSideCheckForShowCheck() (checkPath string) {
	this.createForShowCheck([]string{"production", "staging"}, []string{"petstore_api", "petstore_reviews", "petstore_web", "petstore_admin"})
	this.publishForShowCheck("petstore_api", "1.4.0", showCheckAPIv1Contract)
	this.deployForShowCheck("petstore_api", "1.4.0", "production")
	this.publishForShowCheck("petstore_reviews", "1.0.0", showCheckReviewsContract)
	this.deployForShowCheck("petstore_reviews", "1.0.0", "staging")
	this.publishForShowCheck("petstore_web", "2.3.0", showCheckWebConsumerContract)

	return this.checkForShowCheck("petstore_web", "2.3.0")
}

func (this *IntegrationSuite) providerSideCheckForShowCheck() (checkPath string) {
	this.createForShowCheck([]string{"production"}, []string{"petstore_api", "petstore_reviews", "petstore_web"})
	this.publishForShowCheck("petstore_api", "1.4.0", showCheckAPIv1Contract)
	this.deployForShowCheck("petstore_api", "1.4.0", "production")
	this.publishForShowCheck("petstore_web", "2.2.0", showCheckWebDeployedContract)
	this.deployForShowCheck("petstore_web", "2.2.0", "production")
	this.publishForShowCheck("petstore_reviews", "1.0.0", showCheckReviewsConsumerContract)
	this.deployForShowCheck("petstore_reviews", "1.0.0", "production")
	this.publishForShowCheck("petstore_api", "1.5.0", showCheckAPIv2Contract)

	return this.checkForShowCheck("petstore_api", "1.5.0")
}

func (this *IntegrationSuite) TestShowCheck_ShowsAConsumerSideNoWithItsBreaksGroupedByFieldAndItsFixesSideBySide() {
	checkPath := this.consumerSideCheckForShowCheck()

	status, header, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(body, `<a href="/compatibility" aria-current="page">Compatibility</a>`)
	this.Contains(body, `<p class="res bad">`+showCheckCross+`Blocked</p>`)
	this.Contains(body, `<h1><span class="name">petstore_web</span> <a class="ver" href="/participants/petstore_web/versions/2.3.0">2.3.0</a> can't go to <a class="name" href="`+this.environmentPathForShowCheck("production")+`">production</a></h1>`)
	this.Contains(body, `<p class="sub">checked <time class="time" datetime="`)
	this.Contains(body, `just now</time></p>`)
	this.NotContains(body, `compared with:`)
	this.Contains(body, `<h2 class="h2">Checked against</h2>`)
	this.Equal(4, strings.Count(body, `<details class="cp" open>`))
	this.Equal(4, strings.Count(body, `<summary>`+showCheckChevron+`<span class="role">`))
	this.NotContains(body, `class="legend"`)
	this.NotContains(body, `class="stats"`)

	this.Contains(body, `<p class="ix-name">response 200</p>`)
	this.Contains(body, `<b class="name">petstore_web</b> reads response 200, but <b class="name">petstore_api</b> answers only 204`)
	this.NotContains(body, `declares the endpoint but not this interaction`)
	this.NotContains(body, `<p class="muted">not deployed in production</p>`)
	this.Contains(body, `<b class="name">petstore_web</b> calls <code>GET /admin</code>, but <b class="name">petstore_admin</b> is not deployed in <b class="name">production</b>`)
	this.Contains(body, `<b class="name">petstore_web</b> calls <code>GET /ghosts</code>, but <b class="name">ghost</b> is not deployed in <b class="name">production</b>`)

	this.Contains(body, `<span>Pet.status</span><span class="badge">2 places</span>`)
	this.Contains(body, `<b class="name">petstore_web</b> reads it, but <b class="name">petstore_api</b> doesn&#39;t provide it`)
	this.Contains(body, `<div class="fixes"><div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: stop reading it, or handle its absence in the code and mark it optional</p></div><div class="fix"><p><b>petstore_api</b>: provide it</p></div></div>`)
	this.Contains(body, `<div class="fixes"><div class="fix"><p><b>petstore_reviews</b>: deploy it to production first</p></div></div>`)
	this.NotContains(body, `Fix in`)
	this.NotContains(body, `or fix in`)
	this.Contains(body, `<li><span class="meth">GET</span><span>/pets</span><span class="at">response 200</span><span>at &#34;$[].status&#34;</span></li>`)
	this.Contains(body, `<li><span class="meth">GET</span><span>/pets/*</span><span class="at">response 200</span><span>at &#34;$.status&#34;</span></li>`)

	this.Less(strings.Index(body, `<p class="group-label">Endpoints</p>`), strings.Index(body, `<p class="group-label">Fields</p>`))
}

func (this *IntegrationSuite) TestShowCheck_AConsumerSideNoReadsTheCLIsLinesWordForWord() {
	checkPath := this.consumerSideCheckForShowCheck()

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	lines := showCheckLines(body)
	for _, line := range []string{
		"petstore_web 2.3.0 can't go to production",
		"petstore_web reads response 200, but petstore_api answers only 204",
		"petstore_web: read response 204",
		"petstore_api: answer 200",
		"petstore_web calls GET /reviews, but petstore_reviews is not deployed in production",
		"petstore_reviews: deploy it to production first",
		"petstore_web reads it, but petstore_api doesn't provide it",
		"petstore_web: stop reading it, or handle its absence in the code and mark it optional",
		"petstore_api: provide it",
	} {
		this.Contains(lines, line)
	}
}

func (this *IntegrationSuite) environmentPathForShowCheck(name string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))

	return "/environments/" + strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) TestShowCheck_LinksTheCheckEnvironmentButNotTheSummaryAndNamesNoOtherEnvironment() {
	checkPath := this.consumerSideCheckForShowCheck()

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	summaries := showCheckSummary.FindAllStringSubmatch(body, -1)
	this.Require().Len(summaries, 4)
	for _, summary := range summaries {
		this.NotContains(summary[1], "<a ")
	}
	this.Contains(summaries[0][1], `<span class="role">PROVIDER</span><span class="name">ghost</span><span class="res bad">`+showCheckCross+`1 break</span>`)
	this.Contains(summaries[1][1], `<span class="name">petstore_admin</span><span class="res bad">`+showCheckCross+`1 break</span>`)
	this.Contains(summaries[2][1], `<span class="name">petstore_api</span><span class="res bad">`+showCheckCross+`2 breaks</span>`)
	this.Contains(summaries[3][1], `<span class="name">petstore_reviews</span><span class="res bad">`+showCheckCross+`1 break</span>`)
	this.Contains(body, `can't go to <a class="name" href="`+this.environmentPathForShowCheck("production")+`">production</a></h1>`)
	this.NotContains(body, "staging")
}

func (this *IntegrationSuite) TestShowCheck_CrumbIsTheCheckedParticipantVersionAndEnvironmentAndTheHeadLinksTheVersion() {
	checkPath := this.consumerSideCheckForShowCheck()

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Contains(body, `<nav class="crumbs" aria-label="Breadcrumbs"><a href="/participants">participants</a><span aria-hidden="true">/</span><a href="/participants/petstore_web">petstore_web</a><span aria-hidden="true">/</span><a href="/participants/petstore_web/versions/2.3.0">2.3.0</a><span aria-hidden="true">/</span><span aria-current="page">production</span></nav>`)
	this.Contains(body, `<div class="head">
  <div>`)
	this.Contains(body, `<h1><span class="name">petstore_web</span> <a class="ver" href="/participants/petstore_web/versions/2.3.0">2.3.0</a> can't go to <a class="name" href="`+this.environmentPathForShowCheck("production")+`">production</a></h1>`)
}

func (this *IntegrationSuite) TestShowCheck_LinksRegisteredCounterpartsOutsideTheSummaryAndTheirVersionsOnlyWhenTheyHaveOne() {
	checkPath := this.consumerSideCheckForShowCheck()

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Contains(body, `</summary>
      <div class="cp-links"><a href="/participants/petstore_api">petstore_api</a><span aria-hidden="true">·</span><a href="/participants/petstore_api/versions/1.4.0">version 1.4.0</a></div>`)
	this.Contains(body, `</summary>
      <div class="cp-links"><a href="/participants/petstore_admin">petstore_admin</a></div>`)
	this.Contains(body, `</summary>
      <div class="cp-links"><a href="/participants/petstore_reviews">petstore_reviews</a></div>`)
	this.Equal(3, strings.Count(body, `<div class="cp-links">`))
	this.NotContains(body, `href="/participants/ghost`)
}

func (this *IntegrationSuite) TestShowCheck_VersionLinksArePathEscapedAndDotVersionsHaveNoURL() {
	this.createForShowCheck([]string{"production"}, []string{"petstore_api", "petstore_reviews"})
	this.publishForShowCheck("petstore_api", "..", showCheckAPIv1Contract)
	this.deployForShowCheck("petstore_api", "..", "production")
	this.publishForShowCheck("petstore_reviews", "1.0/beta?rc", showCheckReviewsConsumerContract)
	checkPath := this.checkForShowCheck("petstore_reviews", "1.0/beta?rc")

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Contains(body, `<a class="ver" href="/participants/petstore_reviews/versions/1.0%2Fbeta%3Frc">1.0/beta?rc</a>`)
	this.Contains(body, `<span class="role">PROVIDER</span><a class="name" href="/participants/petstore_api">petstore_api</a><span class="res ok">`)
	this.NotContains(body, `/participants/petstore_api/versions/`)
}

func (this *IntegrationSuite) TestShowCheck_DotVersionOfTheCheckedParticipantHasNoURL() {
	this.createForShowCheck([]string{"production"}, []string{"petstore_reviews"})
	this.publishForShowCheck("petstore_reviews", ".", showCheckReviewsContract)
	checkPath := this.checkForShowCheck("petstore_reviews", ".")

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Contains(body, `<h1><span class="name">petstore_reviews</span> <span class="ver">.</span> can go to`)
	this.Contains(body, `<a href="/participants/petstore_reviews">petstore_reviews</a><span aria-hidden="true">/</span><span>.</span><span aria-hidden="true">/</span><span aria-current="page">production</span></nav>`)
	this.NotContains(body, `/versions/`)
}

func (this *IntegrationSuite) TestShowCheck_ShowsAProviderSideNoWithRemovedOncePerEndpointAndTheCompatibleCounterparts() {
	checkPath := this.providerSideCheckForShowCheck()

	status, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `can't go to`)
	this.Equal(1, strings.Count(body, `<details class="cp" open>`))
	this.Contains(body, `<span class="role">PROVIDER · CONSUMER</span><span class="name">petstore_web</span><span class="res bad">`+showCheckCross+`2 breaks</span>`)

	this.Equal(1, strings.Count(body, `<b class="name">petstore_api</b> removed <code>POST /pets/*/adopt</code>, but <b class="name">petstore_web</b> still calls it`))
	removedAt := strings.Index(body, `<span>/pets/*/adopt</span></div>`)
	this.Require().Positive(removedAt)
	this.NotContains(body[removedAt:removedAt+120], `ix-name`)
	this.Contains(body, `<p class="ix-name">response 404</p>`)
	this.Contains(body, `<b class="name">petstore_api</b> now answers <code>GET /pets/*</code> only with 200, but <b class="name">petstore_web</b> still reads response 404`)
	this.Contains(body, `<div class="fixes"><div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_api</b>: keep it until petstore_web stops calling it</p></div><div class="fix"><p><b>petstore_web</b>: stop calling it</p></div></div>`)

	this.Contains(body, `<div class="cp-row"><span class="role">CONSUMER</span><a class="name" href="/participants/petstore_reviews">petstore_reviews</a><span class="res ok">`+showCheckTick+`Can deploy</span></div>`)
}

func (this *IntegrationSuite) TestShowCheck_AProviderSideNoReadsTheCLIsLinesWordForWord() {
	checkPath := this.providerSideCheckForShowCheck()

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	lines := showCheckLines(body)
	for _, line := range []string{
		"petstore_api 1.5.0 can't go to production",
		"petstore_api removed POST /pets/*/adopt, but petstore_web still calls it",
		"petstore_api: keep it until petstore_web stops calling it",
		"petstore_web: stop calling it",
		"petstore_api now answers GET /pets/* only with 200, but petstore_web still reads response 404",
		"petstore_api: keep answering 404 until petstore_web stops reading it",
		"petstore_web: read response 200",
	} {
		this.Contains(lines, line)
	}
}

func (this *IntegrationSuite) TestShowCheck_YesSaysWhatItWasComparedWithAndListsEachAsCompatible() {
	this.createForShowCheck([]string{"production"}, []string{"petstore_api", "petstore_reviews"})
	this.publishForShowCheck("petstore_api", "1.4.0", showCheckAPIv1Contract)
	this.deployForShowCheck("petstore_api", "1.4.0", "production")
	this.publishForShowCheck("petstore_reviews", "1.0.0", showCheckReviewsConsumerContract)
	checkPath := this.checkForShowCheck("petstore_reviews", "1.0.0")

	status, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<p class="res ok">`+showCheckTick+`Can deploy</p>`)
	this.Contains(body, `<a class="ver" href="/participants/petstore_reviews/versions/1.0.0">1.0.0</a> can go to <a class="name" href="`)
	this.NotContains(body, `compared with:`)
	this.Contains(body, `<title>Can deploy · petstore_reviews 1.0.0 to production · Bidirekt</title>`)
	this.Contains(body, `<h2 class="h2">Checked against</h2>`)
	this.Contains(body, `<div class="cp-row"><span class="role">PROVIDER</span><a class="name" href="/participants/petstore_api">petstore_api</a><span class="res ok">`+showCheckTick+`Can deploy</span></div>`)
	this.NotContains(body, `<details`)
	this.NotContains(body, showCheckNotStored)
}

func (this *IntegrationSuite) TestShowCheck_YesWithNothingToCompareSaysNothingIsDeployedToCompareWith() {
	this.createForShowCheck([]string{"production"}, []string{"petstore_reviews"})
	this.publishForShowCheck("petstore_reviews", "1.0.0", showCheckReviewsContract)
	checkPath := this.checkForShowCheck("petstore_reviews", "1.0.0")

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Contains(body, `<p class="pad muted">nothing deployed in <span class="name">production</span> to compare with</p>`)
	this.Contains(showCheckLines(body), "nothing deployed in production to compare with")
	this.NotContains(body, `compared with:`)
}

func (this *IntegrationSuite) TestShowCheck_KeepsTheEnvironmentNameOfTheCheck() {
	checkPath := this.consumerSideCheckForShowCheck()
	_, err := this.Pool.Exec(context.Background(), `UPDATE environments SET name = 'live' WHERE name = 'production'`)
	this.Require().NoError(err)

	_, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Contains(body, `can't go to <a class="name" href="`+this.environmentPathForShowCheck("live")+`">production</a>`)
	this.Contains(body, `<span aria-current="page">production</span></nav>`)
	this.NotContains(body, `live`)
}

func (this *IntegrationSuite) TestShowCheck_CheckWithoutAStoredReportListsTheCounterpartsByNameWithTheirResult() {
	checkPath := this.providerSideCheckForShowCheck()
	_, err := this.Pool.Exec(context.Background(), `UPDATE compatibility_checks SET report = NULL, environment_name = NULL`)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(context.Background(), `UPDATE compatibility_check_results SET role = NULL`)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(context.Background(), `UPDATE environments SET name = 'live'`)
	this.Require().NoError(err)

	status, _, body := this.getPage(checkPath, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `can't go to <a class="name" href="`)
	this.Contains(body, `">live</a></h1>`)
	this.Contains(body, `<h2 class="h2">Checked against</h2>`)
	this.Contains(body, `<div class="cp-row"><a class="name" href="/participants/petstore_reviews">petstore_reviews</a><span class="res ok">`+showCheckTick+`Can deploy</span></div>`)
	this.Contains(body, `<div class="cp-row"><a class="name" href="/participants/petstore_web">petstore_web</a><span class="res bad">`+showCheckCross+`Blocked</span></div>`)
	this.Contains(body, `<p class="sheet-foot">`+showCheckNotStored+`</p>`)
	this.Less(strings.Index(body, `petstore_web</a>`), strings.Index(body, showCheckNotStored))
	this.NotContains(body, `class="role"`)
	this.NotContains(body, ` break`)
	this.NotContains(body, `<details`)
}

func (this *IntegrationSuite) TestShowCheck_ReadUserSeesThePage() {
	checkPath := this.consumerSideCheckForShowCheck()
	this.createActiveUser(showCheckReaderEmail, model.PermissionRead, showCheckReaderPassword)

	status, _, body := this.getPage(checkPath, this.signInAsUser(showCheckReaderEmail, showCheckReaderPassword))

	this.Equal(http.StatusOK, status)
	this.Contains(body, `can't go to`)
	this.NotContains(body, `method="post" action="/checks`)
}

func (this *IntegrationSuite) TestShowCheck_SignedOutIsRedirectedToSignIn() {
	checkPath := this.consumerSideCheckForShowCheck()

	status, header, _ := this.getPage(checkPath, "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fchecks%2F1", header.Get("Location"))
}

func (this *IntegrationSuite) TestShowCheck_UnknownOrInvalidIdIsNotFound() {
	this.consumerSideCheckForShowCheck()
	cookie := this.signInAsAdmin()

	for _, path := range []string{"/checks/999", "/checks/0", "/checks/01", "/checks/+1", "/checks/abc"} {
		status, header, body := this.getPage(path, cookie)
		this.Equal(http.StatusNotFound, status, path)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), path)
		this.Contains(body, `<div class="code-n">404</div>`, path)
	}
	_, _, missing := this.getPage("/checks/999", cookie)
	this.Contains(missing, "<h1>No check with ID 999</h1>")
	this.Contains(missing, `<a class="btn primary" href="/activity?type=checks">See all checks</a>`)
}
