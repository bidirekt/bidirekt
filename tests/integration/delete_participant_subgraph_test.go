package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
)

const (
	deleteSubgraphGraph = "store"

	deleteSubgraphLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@override"])
`

	deleteSubgraphAPISDL = deleteSubgraphLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
}
`

	deleteSubgraphReviewsSDL = deleteSubgraphLink + `
type Query {
  latestReviews: [String!]!
}

type Pet @key(fields: "id") {
  id: ID!
  reviews: [String!]!
}
`

	deleteSubgraphConflictingPriceSDL = deleteSubgraphLink + `
type Pet @key(fields: "id") {
  id: ID!
  price: String! @shareable
}
`

	deleteSubgraphSharedPriceSDL = deleteSubgraphLink + `
type Pet @key(fields: "id") {
  id: ID!
  price: Int! @shareable
}
`

	deleteSubgraphAPIWithPriceSDL = deleteSubgraphLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
  price: Int! @shareable
}
`

	// While it runs, the graph composes: it takes the price petstore_legacy types apart from petstore_api.
	deleteSubgraphOverridingPriceSDL = deleteSubgraphLink + `
type Pet @key(fields: "id") {
  id: ID!
  price: Int! @shareable @override(from: "petstore_legacy")
}
`

	deleteSubgraphProvidesNoGraph = `contract: bidirekt
provides:
  rest:
    /config:
      get:
        responses:
          200: ~
`
)

func deleteSubgraphConsumer(petField string) string {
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

var (
	deleteSubgraphReadsName     = deleteSubgraphConsumer("name: {type: string}")
	deleteSubgraphReadsReviews  = deleteSubgraphConsumer("reviews: {type: array, items: {type: string}}")
	deleteSubgraphReadsPrice    = deleteSubgraphConsumer("price: {type: integer}")
	deleteSubgraphReadsUnserved = deleteSubgraphConsumer("owner: {type: string}")
)

type deleteSubgraphDependent struct {
	Participant     string   `json:"participant"`
	Environments    []string `json:"environments"`
	NewestPublished bool     `json:"newestPublished"`
}

type deleteSubgraphRunning struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

type deleteSubgraphBlockers struct {
	RunningIn    []deleteSubgraphRunning   `json:"runningIn"`
	Dependents   []deleteSubgraphDependent `json:"dependents"`
	BrokenGraphs []any                     `json:"brokenGraphs"`
}

func (this *IntegrationSuite) mustPostForDeleteSubgraph(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

// setUpDeleteSubgraph registers staging (1), production (2) and the participants.
func (this *IntegrationSuite) setUpDeleteSubgraph(participants ...string) {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForDeleteSubgraph("/api/environments", `{"environment":"`+environment+`"}`)
	}

	for _, participant := range participants {
		this.mustPostForDeleteSubgraph("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForDeleteSubgraph(participant, version, content string, environments ...string) {
	this.mustPostForDeleteSubgraph("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
	this.deployForDeleteSubgraph(participant, version, environments...)
}

func (this *IntegrationSuite) publishSubgraphForDeleteSubgraph(participant, version, sdl string, environments ...string) {
	this.mustPostForDeleteSubgraph("/api/contracts", this.publishBody(participant, version,
		contractFragment{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: " + deleteSubgraphGraph + "\n"},
		contractFragment{"schema.graphqls", sdl},
	))
	this.deployForDeleteSubgraph(participant, version, environments...)
}

func (this *IntegrationSuite) deployForDeleteSubgraph(participant, version string, environments ...string) {
	for _, environment := range environments {
		this.mustPostForDeleteSubgraph("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
	}
}

// decommissionForDeleteSubgraph also asserts that the participant is refused while it runs there.
func (this *IntegrationSuite) decommissionForDeleteSubgraph(participant string, environmentIDs ...int64) {
	var running []int64
	for _, each := range this.subgraphBlockers(participant).RunningIn {
		running = append(running, each.ID)
	}
	this.Require().ElementsMatch(environmentIDs, running)

	token := this.signInToApi(suiteAdminEmail, suiteAdminSecret)
	for _, environmentID := range environmentIDs {
		status, _, body := this.postWithToken("/api/decommission-participant", token, fmt.Sprintf(`{"participant":%q,"environmentId":%d}`, participant, environmentID))
		this.Require().Equal(http.StatusOK, status, body)
	}
}

// subgraphBlockers asks both routes, that work the blockers out alike; a refused participant is still there.
func (this *IntegrationSuite) subgraphBlockers(participant string) (refused deleteSubgraphBlockers) {
	token := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.getWithToken("/api/show-participant-deletion?participant="+participant, token)
	this.Require().Equal(http.StatusOK, status, body)
	var shown deleteSubgraphBlockers
	this.Require().NoError(json.Unmarshal([]byte(body), &shown))

	status, _, body = this.postWithToken("/api/delete-participant", token, `{"participant":"`+participant+`"}`)
	this.Require().Equal(http.StatusConflict, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), &refused))
	this.Equal(shown, refused)

	_, participants := this.get("/api/participants")
	this.Contains(participants, `"`+participant+`"`)

	return refused
}

// assertSubgraphRefused is for a subgraph that runs nowhere.
func (this *IntegrationSuite) assertSubgraphRefused(participant string, dependents ...deleteSubgraphDependent) {
	this.Equal(deleteSubgraphBlockers{
		RunningIn:    []deleteSubgraphRunning{},
		Dependents:   dependents,
		BrokenGraphs: []any{},
	}, this.subgraphBlockers(participant))
}

func (this *IntegrationSuite) assertLostGraphs(participant, lostGraphs string) {
	status, _, body := this.getWithToken("/api/show-participant-deletion?participant="+participant, this.signInToApi(suiteAdminEmail, suiteAdminSecret))
	this.Require().Equal(http.StatusOK, status, body)

	var shown struct {
		LostGraphs json.RawMessage `json:"lostGraphs"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &shown))
	this.JSONEq(lostGraphs, string(shown.LostGraphs))
}

func (this *IntegrationSuite) deleteSubgraphPage(participant string) string {
	status, _, page := this.getPage("/participants/"+participant+"/delete", this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status)

	return page
}

func (this *IntegrationSuite) assertSubgraphDeleted(participant string) {
	token := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.postWithToken("/api/delete-participant", token, `{"participant":"`+participant+`"}`)
	this.Equal(http.StatusOK, status, body)

	_, participants := this.get("/api/participants")
	this.NotContains(participants, `"`+participant+`"`)
}

func (this *IntegrationSuite) TestDeleteSubgraph_ARunningConsumerUsesAFieldOnlyItServes_IsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")
	this.publishForDeleteSubgraph("petstore_web", "2.0.0", deleteSubgraphReadsName)

	this.decommissionForDeleteSubgraph("petstore_reviews", 2)
	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{"production"}, false})
}

func (this *IntegrationSuite) TestDeleteSubgraph_ANewestVersionThatRunsNowhereUsesAFieldOnlyItServes_IsRefusedAndNotReportedAsRunning() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "staging", "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "staging", "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "staging", "production")
	this.publishForDeleteSubgraph("petstore_web", "2.0.0", deleteSubgraphReadsReviews)

	this.decommissionForDeleteSubgraph("petstore_reviews", 1, 2)
	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AVersionBothRunningAndNewest_IsReportedAsBothInTheOrderOfTheEnvironments() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production", "staging")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "production", "staging")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production", "staging")

	this.decommissionForDeleteSubgraph("petstore_reviews", 1, 2)
	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{"staging", "production"}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_ConsumersUseOnlyFieldsTheOthersServe_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "production")
	this.publishForDeleteSubgraph("petstore_web", "0.9.0", deleteSubgraphReadsReviews)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")

	this.decommissionForDeleteSubgraph("petstore_reviews", 2)
	this.assertSubgraphDeleted("petstore_reviews")
}

func (this *IntegrationSuite) deployGraphThatNeedsTheOverrideForDeleteSubgraph() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_legacy", "petstore_prices", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPIWithPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_legacy", "1.0.0", deleteSubgraphConflictingPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_prices", "1.0.0", deleteSubgraphOverridingPriceSDL, "production")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphWouldStopComposingAndHasNoConsumer_IsDeleted() {
	this.deployGraphThatNeedsTheOverrideForDeleteSubgraph()
	this.decommissionForDeleteSubgraph("petstore_prices", 2)

	this.assertSubgraphDeleted("petstore_prices")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheOthersDoNotComposeWithoutIt_EveryConsumerDependsOnItAndThePageSaysWhy() {
	this.deployGraphThatNeedsTheOverrideForDeleteSubgraph()
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.decommissionForDeleteSubgraph("petstore_prices", 2)

	this.assertSubgraphRefused("petstore_prices", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
	this.assertLostGraphs("petstore_prices", `[{"graph":"store","errors":["petstore_api 1.0.0 resolves Pet.price as Int!, but petstore_legacy 1.0.0 as String!"]}]`)
	page := this.deleteSubgraphPage("petstore_prices")
	this.Contains(page, "The other subgraphs of the graph store do not compose without it, so every participant that consumes store depends on it:")
	this.Contains(page, "<li>petstore_api 1.0.0 resolves Pet.price as Int!, but petstore_legacy 1.0.0 as String!</li>")
	this.NotContains(page, "No other subgraph is left")
}

func (this *IntegrationSuite) deployGraphThatDoesNotComposeForDeleteSubgraph() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_legacy", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPIWithPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_legacy", "1.0.0", deleteSubgraphConflictingPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "production")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphComposesNeitherWithNorWithoutIt_EveryConsumerDependsOnIt() {
	this.deployGraphThatDoesNotComposeForDeleteSubgraph()
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.decommissionForDeleteSubgraph("petstore_reviews", 2)

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphComposesOnlyWithoutIt_OnlyAConsumerThatGraphDoesNotServeDependsOnIt() {
	this.deployGraphThatDoesNotComposeForDeleteSubgraph()
	this.mustPostForDeleteSubgraph("/api/participants", `{"participant":"petstore_admin"}`)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.publishForDeleteSubgraph("petstore_admin", "1.0.0", deleteSubgraphReadsUnserved)
	this.decommissionForDeleteSubgraph("petstore_legacy", 2)

	this.assertSubgraphRefused("petstore_legacy", deleteSubgraphDependent{"petstore_admin", []string{}, true})
	this.assertLostGraphs("petstore_legacy", `[]`)
	page := this.deleteSubgraphPage("petstore_legacy")
	this.NotContains(page, "No other subgraph is left")
	this.NotContains(page, "do not compose")

	this.publishForDeleteSubgraph("petstore_admin", "2.0.0", deleteSubgraphReadsName)
	this.assertSubgraphDeleted("petstore_legacy")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphDoesNotComposeTodayAndHasNoConsumer_IsDeleted() {
	this.deployGraphThatDoesNotComposeForDeleteSubgraph()

	this.decommissionForDeleteSubgraph("petstore_reviews", 2)
	this.assertSubgraphDeleted("petstore_reviews")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheLastMemberOfTheGraph_EveryConsumerDependsOnItAndThePageSaysSo() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web", "petstore_admin")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.publishForDeleteSubgraph("petstore_admin", "1.0.0", deleteSubgraphReadsUnserved)

	this.decommissionForDeleteSubgraph("petstore_api", 2)
	this.assertSubgraphRefused("petstore_api",
		deleteSubgraphDependent{"petstore_admin", []string{}, true},
		deleteSubgraphDependent{"petstore_web", []string{"production"}, true},
	)
	this.assertLostGraphs("petstore_api", `[{"graph":"store","errors":[]}]`)
	page := this.deleteSubgraphPage("petstore_api")
	this.Contains(page, "No other subgraph is left in the graph store, so every participant that consumes store depends on it.")
	this.NotContains(page, "do not compose")
}

func (this *IntegrationSuite) TestDeleteSubgraph_AloneInItsGraphAndAConsumerRunsWhereItDoesNot_IsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "staging")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.publishForDeleteSubgraph("petstore_web", "2.0.0", deleteSubgraphProvidesNoGraph)

	this.decommissionForDeleteSubgraph("petstore_api", 1)
	this.assertSubgraphRefused("petstore_api", deleteSubgraphDependent{"petstore_web", []string{"production"}, false})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AloneInItsGraphAndANewestVersionRunsWhereItDoesNot_IsReportedAsBoth() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "staging")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")

	this.decommissionForDeleteSubgraph("petstore_api", 1)
	this.assertSubgraphRefused("petstore_api", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AConsumerUsesAFieldTwoSubgraphsServe_OnlyTheLastOneServingItIsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_catalog", "petstore_prices", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_catalog", "1.0.0", deleteSubgraphSharedPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_prices", "1.0.0", deleteSubgraphSharedPriceSDL, "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsPrice, "production")

	this.decommissionForDeleteSubgraph("petstore_catalog", 2)
	this.assertSubgraphDeleted("petstore_catalog")

	this.decommissionForDeleteSubgraph("petstore_prices", 2)
	this.assertSubgraphRefused("petstore_prices", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_ItConsumesItsOwnGraph_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api")
	this.mustPostForDeleteSubgraph("/api/contracts", this.publishBody("petstore_api", "1.0.0",
		contractFragment{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: " + deleteSubgraphGraph + "\n"},
		contractFragment{"schema.graphqls", deleteSubgraphAPISDL},
		contractFragment{"consumes.yaml", deleteSubgraphReadsName},
	))
	this.deployForDeleteSubgraph("petstore_api", "1.0.0", "production")

	this.decommissionForDeleteSubgraph("petstore_api", 2)
	this.assertSubgraphDeleted("petstore_api")
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereAndAloneInItsGraph_EveryConsumerDependsOnIt() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web", "petstore_admin", "petstore_former")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production", "staging")
	this.publishForDeleteSubgraph("petstore_web", "2.0.0", deleteSubgraphProvidesNoGraph)
	this.publishForDeleteSubgraph("petstore_admin", "1.0.0", deleteSubgraphReadsUnserved)
	this.publishForDeleteSubgraph("petstore_former", "1.0.0", deleteSubgraphReadsName)
	this.publishForDeleteSubgraph("petstore_former", "2.0.0", deleteSubgraphProvidesNoGraph)

	this.assertSubgraphRefused("petstore_api",
		deleteSubgraphDependent{"petstore_admin", []string{}, true},
		deleteSubgraphDependent{"petstore_web", []string{"staging", "production"}, false},
	)
}

func (this *IntegrationSuite) TestDeleteSubgraph_OnlyItsNewestVersionDeclaresTheGraphAndAnOlderOneRuns_EveryConsumerDependsOnIt() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web")
	this.publishForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphProvidesNoGraph, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "2.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName)

	this.decommissionForDeleteSubgraph("petstore_api", 2)
	this.assertSubgraphRefused("petstore_api", deleteSubgraphDependent{"petstore_web", []string{}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereInABrokerWithoutEnvironments_ANewestVersionStillDependsOnIt() {
	for _, participant := range []string{"petstore_api", "petstore_web"} {
		this.mustPostForDeleteSubgraph("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName)

	this.assertSubgraphRefused("petstore_api", deleteSubgraphDependent{"petstore_web", []string{}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereAndNobodyConsumesItsGraph_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)

	this.assertSubgraphDeleted("petstore_api")
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereWithAnotherNewestVersionInItsGraph_AConsumerOfAFieldOnlyItServesDependsOnIt() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereWithAnotherRunningVersionInItsGraph_AConsumerOfAFieldOnlyItServesDependsOnIt() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishForDeleteSubgraph("petstore_api", "2.0.0", deleteSubgraphProvidesNoGraph)
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereAndAnotherLeftItsGraph_IsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_api", "2.0.0", deleteSubgraphProvidesNoGraph, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AConsumerNamingItAndUsingItsGraph_IsListedOnce() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web", "petstore_admin")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "staging", "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "staging", "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")
	namesTheSubgraph := `contract: bidirekt
consumes:
  petstore_reviews:
    graphql:
      query:
        latestReviews: {returns: Reviews}
schemas:
  Reviews: {type: array, items: {type: string}}
`
	this.publishForDeleteSubgraph("petstore_web", "2.0.0", namesTheSubgraph, "staging")
	this.publishForDeleteSubgraph("petstore_admin", "1.0.0", namesTheSubgraph)

	this.decommissionForDeleteSubgraph("petstore_reviews", 1, 2)
	this.assertSubgraphRefused("petstore_reviews",
		deleteSubgraphDependent{"petstore_admin", []string{}, true},
		deleteSubgraphDependent{"petstore_web", []string{"staging", "production"}, true},
	)
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereAndNobodyUsesItsFields_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web", "petstore_admin")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.publishForDeleteSubgraph("petstore_admin", "1.0.0", deleteSubgraphReadsUnserved, "production")

	this.assertSubgraphDeleted("petstore_reviews")
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereAndAnotherAlsoGivesTheUsedField_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_prices", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPIWithPriceSDL)
	this.publishSubgraphForDeleteSubgraph("petstore_prices", "1.0.0", deleteSubgraphSharedPriceSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsPrice, "production")

	this.assertSubgraphDeleted("petstore_prices")
}

func (this *IntegrationSuite) TestDeleteSubgraph_AnotherLeftTheGraphInItsNewestVersion_ItsLastDeployedOneIsTheMember() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_prices", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPIWithPriceSDL)
	this.publishSubgraphForDeleteSubgraph("petstore_api", "2.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_api", "3.0.0", deleteSubgraphProvidesNoGraph)
	this.publishSubgraphForDeleteSubgraph("petstore_prices", "1.0.0", deleteSubgraphSharedPriceSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsPrice, "production")

	this.deployForDeleteSubgraph("petstore_api", "1.0.0", "production")
	this.deployForDeleteSubgraph("petstore_api", "2.0.0", "staging")
	this.assertSubgraphRefused("petstore_prices", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})

	this.deployForDeleteSubgraph("petstore_api", "2.0.0", "production")
	this.deployForDeleteSubgraph("petstore_api", "1.0.0", "production")
	this.assertSubgraphDeleted("petstore_prices")
}

func (this *IntegrationSuite) TestDeleteSubgraph_ADecommissionedSubgraphIsNoMember() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.decommissionForDeleteSubgraph("petstore_api", 2)

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
	this.Contains(this.deleteSubgraphPage("petstore_reviews"), "No other subgraph is left in the graph store")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheOnlyConsumerOfItsGraphIsDecommissioned_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.assertSubgraphRefused("petstore_api", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})

	this.decommissionForDeleteSubgraph("petstore_web", 2)

	this.assertSubgraphDeleted("petstore_api")
}

func (this *IntegrationSuite) TestDeleteSubgraph_AConsumerLosesAFieldItAlreadyMissesAtAnotherPathOfTheSameSchema_IsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_contacts", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphLink+`
type Query { pet(id: ID!): Pet }
type Pet { owner: Owner! vet: Vet! }
type Owner { id: ID! }
type Vet @key(fields: "id") { id: ID! }
`, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_contacts", "1.0.0", deleteSubgraphLink+`
type Vet @key(fields: "id") { id: ID! phone: String! }
`, "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphConsumer("owner: {ref: Contact}, vet: {ref: Contact}")+
		"  Contact: {type: object, properties: {phone: {type: string}}}\n", "production")

	this.decommissionForDeleteSubgraph("petstore_contacts", 2)
	this.assertSubgraphRefused("petstore_contacts", deleteSubgraphDependent{"petstore_web", []string{"production"}, true})
}
