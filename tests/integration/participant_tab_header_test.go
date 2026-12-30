package integration_test

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	participantTabHeaderReaderEmail    = "rui@x.com"
	participantTabHeaderReaderPassword = "participant-tab-header-correct-horse"
)

const participantTabHeaderContract = `contract: bidirekt
provides:
  rest:
    /orders:
      get:
        responses:
          200: ~
`

const participantTabHeaderSubgraphFiles = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key"])

type Query {
  order(id: ID!): Order
}

type Order @key(fields: "id") {
  id: ID!
}
`

var participantTabHeaderTabs = []struct {
	name    string
	path    string
	current string
}{
	{"overview", "", "Overview"},
	{"versions", "/versions", "Versions"},
	{"deployments", "/deployments", "Deployments"},
	{"checks", "/checks", "Checks"},
}

func (this *IntegrationSuite) mustPostForParticipantTabHeader(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) seedForParticipantTabHeader() {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForParticipantTabHeader("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"orders_web", "orders_api", "orders_admin", "orders_subgraph"} {
		this.mustPostForParticipantTabHeader("/api/participants", `{"participant":"`+participant+`"}`)
	}
	for _, published := range []struct{ participant, version string }{
		{"orders_web", "1.0.0"},
		{"orders_web", "1.0.0+build"},
		{"orders_api", "2.0.0"},
	} {
		this.mustPostForParticipantTabHeader("/api/contracts", this.publishBody(published.participant, published.version, contractFragment{"contract.yaml", participantTabHeaderContract}))
	}
	this.mustPostForParticipantTabHeader("/api/contracts", this.publishBody("orders_subgraph", "3.0.0",
		contractFragment{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: orders_graph\n"},
		contractFragment{"orders.graphqls", participantTabHeaderSubgraphFiles}))
	this.mustPostForParticipantTabHeader("/api/deployments", `{"participant":"orders_subgraph","version":"3.0.0","environment":"production"}`)
	for _, deployed := range []struct{ version, environment string }{
		{"1.0.0", "production"},
		{"1.0.0+build", "staging"},
	} {
		this.mustPostForParticipantTabHeader("/api/deployments", `{"participant":"orders_web","version":"`+deployed.version+`","environment":"`+deployed.environment+`"}`)
	}
	this.mustPostForParticipantTabHeader("/api/can-i-deploy", `{"participant":"orders_web","version":"1.0.0+build","environment":"production"}`)
}

func participantTabHeaderNav(participant, current string, counts [4]int) string {
	link := func(path, label string, count int) string {
		ariaCurrent := ""
		if label == current {
			ariaCurrent = ` aria-current="page"`
		}

		return `  <a href="/participants/` + participant + path + `"` + ariaCurrent + `>` + label + ` <span class="count">` + strconv.Itoa(count) + `</span></a>` + "\n"
	}

	return `<nav class="tabs" aria-label="Participant">` + "\n" +
		link("", "Overview", counts[0]) +
		link("/versions", "Versions", counts[1]) +
		link("/deployments", "Deployments", counts[2]) +
		link("/checks", "Checks", counts[3]) +
		`</nav>`
}

func participantTabHeaderHead(participant, sub string) string {
	return strings.Join([]string{
		`<div class="head">`,
		`  <div>`,
		`    <h1 class="mono">` + participant + `</h1>`,
		`    <p class="sub">` + sub,
	}, "\n")
}

func participantTabHeaderButtons(participant string, published bool) string {
	rename := ""
	if !published {
		rename = `<a class="btn" href="/participants/` + participant + `/rename">Rename</a>`
	}

	return `  <div class="acts">` + rename + `<a class="btn danger" href="/participants/` + participant + `/delete">Delete participant</a></div>` + "\n"
}

func (this *IntegrationSuite) TestParticipantTabHeader_EveryTabRendersTheSameHeaderAndOnlyTheAdminSeesRenameWhileItNeverPublishedAndDelete() {
	this.seedForParticipantTabHeader()
	this.createActiveUser(participantTabHeaderReaderEmail, model.PermissionRead, participantTabHeaderReaderPassword)
	adminCookie := this.signInAsAdmin()

	viewers := []struct {
		name   string
		cookie string
		admin  bool
	}{
		{"admin", adminCookie, true},
		{"writer", this.signInAsUser(suiteWriterEmail, suiteWriterPassword), false},
		{"reader", this.signInAsUser(participantTabHeaderReaderEmail, participantTabHeaderReaderPassword), false},
	}
	participants := []struct {
		name   string
		sub    string
		counts [4]int
	}{
		{name: "orders_web", sub: `Calls none · called by none · newest published <time`, counts: [4]int{2, 2, 2, 1}},
		{name: "orders_api", sub: `Calls none · called by none · newest published <time`, counts: [4]int{2, 1, 0, 0}},
		{name: "orders_admin", sub: `Calls none · called by none · never published</p>`, counts: [4]int{2, 0, 0, 0}},
		{name: "orders_subgraph", sub: `Calls none · called by none · newest published <time`, counts: [4]int{2, 1, 1, 0}},
	}

	for _, viewer := range viewers {
		for _, participant := range participants {
			for _, tab := range participantTabHeaderTabs {
				this.Run(viewer.name+"/"+participant.name+"/"+tab.name, func() {
					status, _, body := this.getPage("/participants/"+participant.name+tab.path, viewer.cookie)

					this.Require().Equal(http.StatusOK, status, body)
					head := participantTabHeaderHead(participant.name, participant.sub)
					at := strings.Index(body, head)
					this.Require().GreaterOrEqual(at, 0, body)
					this.Equal(1, strings.Count(body, head), body)
					buttons := ""
					if viewer.admin {
						buttons = participantTabHeaderButtons(participant.name, participant.counts[1] > 0)
					} else {
						this.NotContains(body, "Delete participant")
						this.NotContains(body, "/delete")
						this.NotContains(body, "/rename")
					}
					this.Contains(body[at:], "</p>\n  </div>\n"+buttons+"</div>\n"+participantTabHeaderNav(participant.name, tab.current, participant.counts), body)
				})
			}
		}
	}

	status, _, body := this.getPage("/participants/orders_subgraph", adminCookie)
	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<span class="badges"><a class="badge wrap" href="/graphs/orders_graph">graph orders_graph</a></span>`)
}
