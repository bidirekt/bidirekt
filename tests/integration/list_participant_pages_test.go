package integration_test

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listParticipantPagesReaderEmail    = "reader@x.com"
	listParticipantPagesReaderPassword = "reader-correct-horse-battery"
)

const listParticipantPagesContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

const listParticipantPagesWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
  petstore_billing:
    rest:
      /bills:
        get:
          responses:
            200: ~
`

var listParticipantPagesRowName = regexp.MustCompile(`<a class="name" href="/participants/([a-z0-9_]+)">`)

func (this *IntegrationSuite) mustPostForListParticipantPages(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) publishForListParticipantPages(participant, version string) {
	this.mustPostForListParticipantPages("/api/contracts",
		this.publishBody(participant, version, contractFragment{"contract.yaml", listParticipantPagesContract}))
}

func (this *IntegrationSuite) deployForListParticipantPages(participant, version, environment string) {
	this.mustPostForListParticipantPages("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) createParticipantsForListParticipantPages(names ...string) {
	for _, name := range names {
		this.mustPostForListParticipantPages("/api/participants", `{"participant":"`+name+`"}`)
	}
}

func (this *IntegrationSuite) insertParticipantsForListParticipantPages(count int) {
	_, err := this.Pool.Exec(context.Background(),
		`INSERT INTO participants (name) SELECT 'service_' || lpad(n::text, 2, '0') FROM generate_series(1, $1) n`, count)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) TestListParticipantPages_ShowsCallsCalledByAndNewestPublished() {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForListParticipantPages("/api/environments", `{"environment":"`+environment+`"}`)
	}
	this.createParticipantsForListParticipantPages("petstore_web", "petstore_api", "petstore_admin", "petstore_reviews")
	this.publishForListParticipantPages("petstore_api", "1.4.0")
	this.deployForListParticipantPages("petstore_api", "1.4.0", "production")
	this.mustPostForListParticipantPages("/api/contracts",
		this.publishBody("petstore_web", "2.3.0", contractFragment{"contract.yaml", listParticipantPagesWebContract}))
	this.deployForListParticipantPages("petstore_web", "2.3.0", "staging")
	this.publishForListParticipantPages("petstore_reviews", "1.0.0")

	status, header, body := this.getPage("/participants", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(body, `<h1>Participants</h1>`)
	this.Contains(body, `<a href="/participants" aria-current="page">Participants</a>`)
	this.Contains(body, `<a href="/participants?tab=all" aria-current="page">All <span class="count">4</span></a>`)
	this.Contains(body, `<a href="/participants?tab=never-published">Never published <span class="count">1</span></a>`)

	rows := strings.Split(body, "<tr>")[2:]
	this.Require().Len(rows, 4)

	this.Contains(rows[0], `<a class="name" href="/participants/petstore_admin">petstore_admin</a>`)
	this.Contains(rows[0], `<td colspan="3"><span class="muted">never published — nothing to show yet</span></td>`)

	this.Contains(rows[1], `<a class="name" href="/participants/petstore_api">petstore_api</a>`)
	this.Contains(rows[1], `<td><span class="muted">none</span></td>
        <td><a href="/participants/petstore_api">1 participant</a></td>`)
	this.Contains(rows[1], `just now</time></td>`)

	this.Contains(rows[2], `<a class="name" href="/participants/petstore_reviews">petstore_reviews</a>`)
	this.Contains(rows[2], `<td colspan="2"><span class="muted">shares no resource with anyone</span></td>`)
	this.Contains(rows[2], `just now</time></td>`)

	this.Contains(rows[3], `<a class="name" href="/participants/petstore_web">petstore_web</a>`)
	this.Contains(rows[3], `<td><a href="/participants/petstore_web">2 participants</a></td>
        <td><span class="muted">none</span></td>`)

	this.Contains(body, `Showing 1–4 of 4`)
	this.NotContains(body, `bidirekt create-participant`)
}

func (this *IntegrationSuite) TestListParticipantPages_NeverPublishedTabAndNameFilterCombine() {
	this.createParticipantsForListParticipantPages("petstore_web", "petstore_api", "orders_api")
	this.publishForListParticipantPages("petstore_api", "1.0.0")
	cookie := this.signInAsAdmin()

	_, _, body := this.getPage("/participants?tab=never-published", cookie)
	this.Equal([]string{`<a class="name" href="/participants/orders_api">`, `<a class="name" href="/participants/petstore_web">`},
		listParticipantPagesRowName.FindAllString(body, -1))

	_, _, body = this.getPage("/participants?tab=never-published&name=PET", cookie)
	this.Equal([]string{`<a class="name" href="/participants/petstore_web">`}, listParticipantPagesRowName.FindAllString(body, -1))
	this.Contains(body, `<a href="/participants?name=PET&amp;tab=all">All <span class="count">2</span></a>`)
	this.Contains(body, `<a href="/participants?name=PET&amp;tab=never-published" aria-current="page">Never published <span class="count">1</span></a>`)
	this.Contains(body, `<form method="get" action="/participants" class="mx-filter" data-submit-on-change hx-sync="this:replace">`)
	this.Contains(body, `<input type="hidden" name="tab" value="never-published">`)
	this.NotContains(body, `>Filter</button>`)

	_, _, body = this.getPage("/participants?name=ghost", cookie)
	this.Contains(body, `No participant matches &#34;ghost&#34;.`)

	_, _, body = this.getPage("/participants?tab=never-published&name=petstore_api", cookie)
	this.Contains(body, `No participant matching &#34;petstore_api&#34; is unpublished.`)

	status, _, _ := this.getPage("/participants?tab=blocked", cookie)
	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListParticipantPages_SortedByteWise() {
	this.createParticipantsForListParticipantPages("ordersapi", "orders_web", "orders2")

	_, _, body := this.getPage("/participants", this.signInAsAdmin())

	var names []string
	for _, match := range listParticipantPagesRowName.FindAllStringSubmatch(body, -1) {
		names = append(names, match[1])
	}
	this.Equal([]string{"orders2", "orders_web", "ordersapi"}, names)
}

func (this *IntegrationSuite) TestListParticipantPages_EmptyListShowsTheCliCommand() {
	status, _, body := this.getPage("/participants", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `No participants yet`)
	this.Contains(body, `<code class="cmd">bidirekt create-participant</code>`)
	this.NotContains(body, `<table`)
}

func (this *IntegrationSuite) TestListParticipantPages_PaginatesTwentyFiveAPage() {
	this.insertParticipantsForListParticipantPages(26)
	cookie := this.signInAsAdmin()

	_, _, first := this.getPage("/participants", cookie)
	this.Equal(25, len(listParticipantPagesRowName.FindAllString(first, -1)))
	this.Contains(first, `Showing 1–25 of 26`)
	this.Contains(first, `<a href="/participants?page=2" rel="next">Next ›</a>`)

	status, _, second := this.getPage("/participants?page=2", cookie)
	this.Require().Equal(http.StatusOK, status)
	this.Equal([]string{`<a class="name" href="/participants/service_26">`}, listParticipantPagesRowName.FindAllString(second, -1))
	this.Contains(second, `Showing 26–26 of 26`)
	this.Contains(second, `<a href="/participants?page=1" rel="prev">‹ Previous</a>`)
}

func (this *IntegrationSuite) TestListParticipantPages_InvalidOrPastTheLastPageIsNotFound() {
	this.insertParticipantsForListParticipantPages(26)
	cookie := this.signInAsAdmin()

	for _, path := range []string{"/participants?page=3", "/participants?page=0", "/participants?page=01", "/participants?page=%2B1", "/participants?page=", "/participants?page=abc"} {
		status, header, body := this.getPage(path, cookie)
		this.Equal(http.StatusNotFound, status, path)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), path)
		this.Contains(body, "Not Found", path)
	}
}

func (this *IntegrationSuite) TestListParticipantPages_PageWhoseOffsetWouldOverflowIsNotFound() {
	status, header, body := this.getPage("/participants?page=400000000000000000", this.signInAsAdmin())

	this.Equal(http.StatusNotFound, status)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Contains(body, "Not Found")
}

func (this *IntegrationSuite) TestListParticipantPages_EmptyListHasOnlyTheFirstPage() {
	status, _, _ := this.getPage("/participants?page=2", this.signInAsAdmin())

	this.Equal(http.StatusNotFound, status)
}

func (this *IntegrationSuite) TestListParticipantPages_ReadUserSeesThePageWithoutWriteActions() {
	this.createParticipantsForListParticipantPages("petstore_api")
	this.createActiveUser(listParticipantPagesReaderEmail, model.PermissionRead, listParticipantPagesReaderPassword)

	status, _, body := this.getPage("/participants", this.signInAsUser(listParticipantPagesReaderEmail, listParticipantPagesReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<a class="name" href="/participants/petstore_api">petstore_api</a>`)
	this.NotContains(body, `href="/participants/new-participant"`)
	this.NotContains(body, `method="post" action="/participants`)
	this.NotContains(body, `href="/users"`)
}

func (this *IntegrationSuite) TestListParticipantPages_SignedOutIsRedirectedToSignIn() {
	status, header, _ := this.getPage("/participants", "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fparticipants", header.Get("Location"))
}

func (this *IntegrationSuite) TestListParticipantPages_ParticipantLinksArePathEscaped() {
	this.createParticipantsForListParticipantPages("orders_web")

	status, _, body := this.getPage("/participants", this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<td><a class="name" href="/participants/orders_web">orders_web</a></td>`)
}
