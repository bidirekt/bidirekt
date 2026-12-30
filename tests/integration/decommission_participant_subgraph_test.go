package integration_test

import (
	"fmt"
	"net/http"
)

const (
	decommissionSubgraphLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@override"])
`
	decommissionSubgraphAPISDL = decommissionSubgraphLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
  price: Int! @shareable
}
`
	decommissionSubgraphReviewsSDL = decommissionSubgraphLink + `
type Pet @key(fields: "id") {
  id: ID!
  reviews: [String!]!
}
`
	decommissionSubgraphLegacySDL = decommissionSubgraphLink + `
type Pet @key(fields: "id") {
  id: ID!
  price: String! @shareable
}
`
	// While it runs, the graph composes: it takes the price petstore_legacy types apart from petstore_api.
	decommissionSubgraphPricesSDL = decommissionSubgraphLink + `
type Pet @key(fields: "id") {
  id: ID!
  price: Int! @shareable @override(from: "petstore_legacy")
}
`
)

func decommissionSubgraphConsumer(petField string) string {
	return `contract: bidirekt
consumes:
  store:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {` + petField + `}}
`
}

func (this *IntegrationSuite) mustPostForDecommissionSubgraph(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

// setUpDecommissionSubgraph registers staging (1), production (2) and the participants.
func (this *IntegrationSuite) setUpDecommissionSubgraph(participants ...string) {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForDecommissionSubgraph("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForDecommissionSubgraph("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForDecommissionSubgraph(participant, version string, files []contractFragment, environments ...string) {
	this.mustPostForDecommissionSubgraph("/api/contracts", this.publishBody(participant, version, files...))
	for _, environment := range environments {
		this.mustPostForDecommissionSubgraph("/api/deployments", fmt.Sprintf(`{"participant":%q,"version":%q,"environment":%q}`, participant, version, environment))
	}
}

func decommissionSubgraphFiles(sdl string) []contractFragment {
	return []contractFragment{
		{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: store\n"},
		{"schema.graphqls", sdl},
	}
}

func decommissionSubgraphConsumerFiles(petField string) []contractFragment {
	return []contractFragment{{"contract.yaml", decommissionSubgraphConsumer(petField)}}
}

func (this *IntegrationSuite) assertDecommissionBreaks(participant string, environmentID int, environment, dependents, brokenGraphs string) {
	token := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.getWithToken(fmt.Sprintf("/api/show-participant-decommission?participant=%s&environmentId=%d", participant, environmentID), token)

	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(fmt.Sprintf(`{"message":"participant decommission","participant":%q,"environment":{"id":%d,"name":%q},"version":"1.0.0","dependents":%s,"brokenGraphs":%s}`,
		participant, environmentID, environment, dependents, brokenGraphs), body)
}

func (this *IntegrationSuite) TestDecommissionSubgraph_AConsumerRunningThereLosesAField() {
	this.setUpDecommissionSubgraph("petstore_api", "petstore_reviews", "petstore_web", "petstore_admin", "petstore_kiosk")
	this.publishForDecommissionSubgraph("petstore_api", "1.0.0", decommissionSubgraphFiles(decommissionSubgraphAPISDL), "staging", "production")
	this.publishForDecommissionSubgraph("petstore_reviews", "1.0.0", decommissionSubgraphFiles(decommissionSubgraphReviewsSDL), "staging", "production")
	this.publishForDecommissionSubgraph("petstore_web", "1.0.0", decommissionSubgraphConsumerFiles("reviews: {type: array, items: {type: string}}"), "production")
	this.publishForDecommissionSubgraph("petstore_admin", "1.0.0", decommissionSubgraphConsumerFiles("name: {type: string}"), "production")
	this.publishForDecommissionSubgraph("petstore_kiosk", "1.0.0", decommissionSubgraphConsumerFiles("reviews: {type: array, items: {type: string}}"))

	this.assertDecommissionBreaks("petstore_reviews", 2, "production",
		`[{"participant":"petstore_web","environments":["production"],"newestPublished":true}]`, `[]`)
	this.assertDecommissionBreaks("petstore_reviews", 1, "staging", `[]`, `[]`)
}

func (this *IntegrationSuite) TestDecommissionSubgraph_TheGraphWouldStopComposing_AndItIsNotRefused() {
	this.setUpDecommissionSubgraph("petstore_api", "petstore_legacy", "petstore_prices", "petstore_web")
	this.publishForDecommissionSubgraph("petstore_api", "1.0.0", decommissionSubgraphFiles(decommissionSubgraphAPISDL), "staging", "production")
	this.publishForDecommissionSubgraph("petstore_legacy", "1.0.0", decommissionSubgraphFiles(decommissionSubgraphLegacySDL), "production")
	this.publishForDecommissionSubgraph("petstore_prices", "1.0.0", decommissionSubgraphFiles(decommissionSubgraphPricesSDL), "staging", "production")
	brokenGraphs := `[{"graph":"store","environment":"production","errors":["petstore_api 1.0.0 resolves Pet.price as Int!, but petstore_legacy 1.0.0 as String!"]}]`

	this.assertDecommissionBreaks("petstore_prices", 2, "production", `[]`, brokenGraphs)
	this.assertDecommissionBreaks("petstore_prices", 1, "staging", `[]`, `[]`)

	this.publishForDecommissionSubgraph("petstore_web", "1.0.0", decommissionSubgraphConsumerFiles("name: {type: string}"), "production")
	this.assertDecommissionBreaks("petstore_prices", 2, "production",
		`[{"participant":"petstore_web","environments":["production"],"newestPublished":true}]`, brokenGraphs)

	status, _, body := this.postWithToken("/api/decommission-participant", this.signInToApi(suiteAdminEmail, suiteAdminSecret), `{"participant":"petstore_prices","environmentId":2}`)
	this.Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) TestDecommissionSubgraph_TheLastMemberThere_EveryConsumerThereDependsOnIt() {
	this.setUpDecommissionSubgraph("petstore_api", "petstore_web")
	this.publishForDecommissionSubgraph("petstore_api", "1.0.0", decommissionSubgraphFiles(decommissionSubgraphAPISDL), "staging", "production")
	this.publishForDecommissionSubgraph("petstore_web", "1.0.0", decommissionSubgraphConsumerFiles("name: {type: string}"), "production")

	this.assertDecommissionBreaks("petstore_api", 2, "production",
		`[{"participant":"petstore_web","environments":["production"],"newestPublished":true}]`, `[]`)
}
