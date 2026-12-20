package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

const graphLinksFederationLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key"])
`

const graphLinksAPISDL = graphLinksFederationLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
}
`

const graphLinksWebContract = `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {id: {type: string}, name: {type: string}}}
`

func graphLinksGraphFile(graph string) contractFragment {
	return contractFragment{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: " + graph + "\n"}
}

func (this *IntegrationSuite) mustPostForGraphLinks(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) createForGraphLinks(environments, participants []string) {
	for _, environment := range environments {
		this.mustPostForGraphLinks("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForGraphLinks("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) deployForGraphLinks(participant, version, environment string) {
	this.mustPostForGraphLinks("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkPageForGraphLinks(participant, version string) string {
	this.mustPostForGraphLinks("/api/can-i-deploy", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)

	var checkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	status, _, body := this.getPage("/checks/"+strconv.FormatInt(checkID, 10), this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status, body)

	return body
}

func (this *IntegrationSuite) TestGraphLinks_TheSubgraphPageLinksTheGraphOfEachEnvironmentsDeployedVersion() {
	this.createForGraphLinks([]string{"development", "production", "staging"}, []string{"petstore_api"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.3.0",
		graphLinksGraphFile("petstore_legacy_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.deployForGraphLinks("petstore_api", "1.4.0", "development")
	this.deployForGraphLinks("petstore_api", "1.4.0", "production")
	this.deployForGraphLinks("petstore_api", "1.3.0", "staging")

	status, _, body := this.getPage("/participants/petstore_api", this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status, body)

	rows := map[string]string{}
	for _, row := range strings.Split(body, "<tr>")[2:] {
		for _, environment := range []string{"development", "production", "staging"} {
			if strings.Contains(row, `">`+environment+`</a></th>`) {
				rows[environment] = row
			}
		}
	}
	this.Contains(rows["development"], `<span class="badges"><a class="badge wrap" href="/graphs/petstore_graph">graph petstore_graph</a></span>`)
	this.Contains(rows["production"], `<span class="badges"><a class="badge wrap" href="/graphs/petstore_graph">graph petstore_graph</a></span>`)
	this.Contains(rows["staging"], `<span class="badges"><a class="badge wrap" href="/graphs/petstore_legacy_graph">graph petstore_legacy_graph</a></span>`)
	this.Equal(3, strings.Count(body, `<a class="badge wrap" href="/graphs/`))
}

func (this *IntegrationSuite) TestGraphLinks_TheSubgraphIsCalledByTheGraphsConsumersWhereItIsAMember() {
	this.createForGraphLinks([]string{"production", "staging"}, []string{"petstore_api", "petstore_web"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", graphLinksWebContract}))
	this.deployForGraphLinks("petstore_api", "1.4.0", "production")
	this.deployForGraphLinks("petstore_web", "3.0.0", "staging")
	cookie := this.signInAsAdmin()

	_, _, body := this.getPage("/participants/petstore_api", cookie)
	this.Contains(body, `called by none`)
	this.Contains(body, `No participant calls <span class="name">petstore_api</span>.`)

	this.deployForGraphLinks("petstore_web", "3.0.0", "production")

	_, _, body = this.getPage("/participants/petstore_api", cookie)
	this.Contains(body, `called by 1 participant`)
	this.Contains(body, `<li><span class="role">CONSUMER</span><a class="name" href="/participants/petstore_web">petstore_web</a></li>`)

	_, _, list := this.getPage("/participants", cookie)
	this.Contains(list, `<td><span class="muted">none</span></td>
        <td><a href="/participants/petstore_api">1 participant</a></td>`)
}

func (this *IntegrationSuite) TestGraphLinks_AGraphCountsAsOneProviderAndLinksItsPage() {
	this.createForGraphLinks([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", graphLinksWebContract}))

	_, _, body := this.getPage("/participants/petstore_web", this.signInAsAdmin())

	this.Contains(body, `Calls 1 participant · called by none`)
	this.Contains(body, `<li><span class="role">PROVIDER</span><a class="name" href="/graphs/petstore_graph">petstore_graph</a></li>`)
}

func (this *IntegrationSuite) TestGraphLinks_TheCheckOfAGraphConsumerLinksTheGraphByName() {
	this.createForGraphLinks([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", graphLinksWebContract}))
	this.deployForGraphLinks("petstore_api", "1.4.0", "production")

	body := this.checkPageForGraphLinks("petstore_web", "3.0.0")

	this.Contains(body, `<a class="name" href="/graphs/petstore_graph">petstore_graph</a>`)
	this.NotContains(body, `href="/participants/petstore_graph`)
}

func (this *IntegrationSuite) TestGraphLinks_ABreakingGraphCounterpartLinksTheGraphByName() {
	this.createForGraphLinks([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", graphLinksWebContract}))

	body := this.checkPageForGraphLinks("petstore_web", "3.0.0")

	this.Contains(body, `</summary>
      <div class="cp-links"><a href="/graphs/petstore_graph">petstore_graph</a></div>`)
}

func (this *IntegrationSuite) readApiForGraphLinks(path string, into any) {
	status, body := this.get(path)
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NotContains(body, `"url"`)
	this.Require().NoError(json.Unmarshal([]byte(body), into))
}

func (this *IntegrationSuite) TestGraphLinks_TheSubgraphOverviewApiNamesTheGraphOfEachEnvironmentsDeployedVersion() {
	this.createForGraphLinks([]string{"production", "staging"}, []string{"petstore_api"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.3.0",
		graphLinksGraphFile("petstore_legacy_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.deployForGraphLinks("petstore_api", "1.4.0", "production")
	this.deployForGraphLinks("petstore_api", "1.3.0", "staging")

	var overview struct {
		Links []map[string]any `json:"links"`
	}
	this.readApiForGraphLinks("/api/show-participant-overview?name=petstore_api", &overview)

	this.ElementsMatch([]map[string]any{
		{"environmentId": float64(1), "label": "graph petstore_graph", "graph": "petstore_graph"},
		{"environmentId": float64(2), "label": "graph petstore_legacy_graph", "graph": "petstore_legacy_graph"},
	}, overview.Links)
}

func (this *IntegrationSuite) TestGraphLinks_TheConsumerOverviewApiNamesTheGraphItCalls() {
	this.createForGraphLinks([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", graphLinksWebContract}))

	var overview struct {
		Calls []map[string]any `json:"calls"`
	}
	this.readApiForGraphLinks("/api/show-participant-overview?name=petstore_web", &overview)

	this.Equal([]map[string]any{{"name": "petstore_graph", "registered": false, "graph": "petstore_graph"}}, overview.Calls)
}

func (this *IntegrationSuite) TestGraphLinks_TheCheckApiNamesTheGraphCounterpart() {
	this.createForGraphLinks([]string{"production"}, []string{"petstore_api", "petstore_web"})
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_api", "1.4.0",
		graphLinksGraphFile("petstore_graph"), contractFragment{"api.graphqls", graphLinksAPISDL}))
	this.mustPostForGraphLinks("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", graphLinksWebContract}))
	this.deployForGraphLinks("petstore_api", "1.4.0", "production")
	this.mustPostForGraphLinks("/api/can-i-deploy", `{"participant":"petstore_web","version":"3.0.0","environment":"production"}`)

	var checkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	var check struct {
		Report struct {
			Counterparts []map[string]any `json:"counterparts"`
		} `json:"report"`
	}
	this.readApiForGraphLinks("/api/show-check?id="+strconv.FormatInt(checkID, 10), &check)

	this.Require().Len(check.Report.Counterparts, 1)
	this.Equal("petstore_graph", check.Report.Counterparts[0]["name"])
	this.Equal("petstore_graph", check.Report.Counterparts[0]["graph"])
}
