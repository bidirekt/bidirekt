package integration_test

import (
	"encoding/json"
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

type deleteSubgraphBrokenGraph struct {
	Graph       string   `json:"graph"`
	Environment string   `json:"environment"`
	Errors      []string `json:"errors"`
}

type deleteSubgraphBlockers struct {
	Dependents   []deleteSubgraphDependent   `json:"dependents"`
	BrokenGraphs []deleteSubgraphBrokenGraph `json:"brokenGraphs"`
}

func (this *IntegrationSuite) mustPostForDeleteSubgraph(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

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

// Both routes work the blockers out, so both are asked; a refused participant is still there.
func (this *IntegrationSuite) assertSubgraphRefused(participant string, expected deleteSubgraphBlockers) {
	token := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.getWithToken("/api/show-participant-deletion?participant="+participant, token)
	this.Require().Equal(http.StatusOK, status, body)
	var shown deleteSubgraphBlockers
	this.Require().NoError(json.Unmarshal([]byte(body), &shown))
	this.Equal(expected, shown)

	status, _, body = this.postWithToken("/api/delete-participant", token, `{"participant":"`+participant+`"}`)
	this.Require().Equal(http.StatusConflict, status, body)
	var refused deleteSubgraphBlockers
	this.Require().NoError(json.Unmarshal([]byte(body), &refused))
	this.Equal(expected, refused)

	_, participants := this.get("/api/participants")
	this.Contains(participants, `"`+participant+`"`)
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

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"production"}, false}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_ANewestVersionThatRunsNowhereUsesAFieldOnlyItServes_IsRefusedAndNotReportedAsRunning() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "staging", "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "staging", "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "staging", "production")
	this.publishForDeleteSubgraph("petstore_web", "2.0.0", deleteSubgraphReadsReviews)

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{}, true}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AVersionBothRunningAndNewest_IsReportedAsBothInTheOrderOfTheEnvironments() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production", "staging")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "production", "staging")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production", "staging")

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"staging", "production"}, true}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_ConsumersUseOnlyFieldsTheOthersServe_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "production")
	this.publishForDeleteSubgraph("petstore_web", "0.9.0", deleteSubgraphReadsReviews)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")

	this.assertSubgraphDeleted("petstore_reviews")
}

func (this *IntegrationSuite) deployGraphThatNeedsTheOverrideForDeleteSubgraph() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_legacy", "petstore_prices", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPIWithPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_legacy", "1.0.0", deleteSubgraphConflictingPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_prices", "1.0.0", deleteSubgraphOverridingPriceSDL, "production")
}

var deleteSubgraphBrokenByThePrice = []deleteSubgraphBrokenGraph{{
	Graph:       deleteSubgraphGraph,
	Environment: "production",
	Errors:      []string{"petstore_api 1.0.0 resolves Pet.price as Int!, but petstore_legacy 1.0.0 as String!"},
}}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphWouldStopComposingAndHasNoConsumer_IsRefusedWithTheGraph() {
	this.deployGraphThatNeedsTheOverrideForDeleteSubgraph()

	this.assertSubgraphRefused("petstore_prices", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{},
		BrokenGraphs: deleteSubgraphBrokenByThePrice,
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphWouldStopComposing_EachConsumerDependsOnItToo() {
	this.deployGraphThatNeedsTheOverrideForDeleteSubgraph()
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")

	this.assertSubgraphRefused("petstore_prices", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"production"}, true}},
		BrokenGraphs: deleteSubgraphBrokenByThePrice,
	})
}

func (this *IntegrationSuite) deployGraphThatDoesNotComposeForDeleteSubgraph() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_legacy", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPIWithPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_legacy", "1.0.0", deleteSubgraphConflictingPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL, "production")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphDoesNotComposeToday_EveryConsumerDependsOnIt() {
	this.deployGraphThatDoesNotComposeForDeleteSubgraph()
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")

	for _, subgraph := range []string{"petstore_reviews", "petstore_legacy"} {
		this.assertSubgraphRefused(subgraph, deleteSubgraphBlockers{
			Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"production"}, true}},
			BrokenGraphs: []deleteSubgraphBrokenGraph{},
		})
	}
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheGraphDoesNotComposeTodayAndHasNoConsumer_IsDeleted() {
	this.deployGraphThatDoesNotComposeForDeleteSubgraph()

	this.assertSubgraphDeleted("petstore_reviews")
}

func (this *IntegrationSuite) TestDeleteSubgraph_TheLastMemberOfTheGraph_EveryConsumerDependsOnItAndTheGraphIsNotBroken() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web", "petstore_admin")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.publishForDeleteSubgraph("petstore_admin", "1.0.0", deleteSubgraphReadsUnserved)

	this.assertSubgraphRefused("petstore_api", deleteSubgraphBlockers{
		Dependents: []deleteSubgraphDependent{
			{"petstore_admin", []string{}, true},
			{"petstore_web", []string{"production"}, true},
		},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AloneInItsGraphAndAConsumerRunsWhereItDoesNot_IsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "staging")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")
	this.publishForDeleteSubgraph("petstore_web", "2.0.0", deleteSubgraphProvidesNoGraph)

	this.assertSubgraphRefused("petstore_api", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"production"}, false}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AloneInItsGraphAndANewestVersionRunsWhereItDoesNot_IsReportedAsBoth() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "staging")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName, "production")

	this.assertSubgraphRefused("petstore_api", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"production"}, true}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_AConsumerUsesAFieldTwoSubgraphsServe_OnlyTheLastOneServingItIsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_catalog", "petstore_prices", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_catalog", "1.0.0", deleteSubgraphSharedPriceSDL, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_prices", "1.0.0", deleteSubgraphSharedPriceSDL, "production")
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsPrice, "production")

	this.assertSubgraphDeleted("petstore_catalog")

	this.assertSubgraphRefused("petstore_prices", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"production"}, true}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_ItConsumesItsOwnGraph_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api")
	this.mustPostForDeleteSubgraph("/api/contracts", this.publishBody("petstore_api", "1.0.0",
		contractFragment{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: " + deleteSubgraphGraph + "\n"},
		contractFragment{"schema.graphqls", deleteSubgraphAPISDL},
		contractFragment{"consumes.yaml", deleteSubgraphReadsName},
	))
	this.deployForDeleteSubgraph("petstore_api", "1.0.0", "production")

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

	this.assertSubgraphRefused("petstore_api", deleteSubgraphBlockers{
		Dependents: []deleteSubgraphDependent{
			{"petstore_admin", []string{}, true},
			{"petstore_web", []string{"staging", "production"}, false},
		},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_OnlyItsNewestVersionDeclaresTheGraphAndAnOlderOneRuns_EveryConsumerDependsOnIt() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_web")
	this.publishForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphProvidesNoGraph, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "2.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName)

	this.assertSubgraphRefused("petstore_api", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{}, true}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereInABrokerWithoutEnvironments_ANewestVersionStillDependsOnIt() {
	for _, participant := range []string{"petstore_api", "petstore_web"} {
		this.mustPostForDeleteSubgraph("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsName)

	this.assertSubgraphRefused("petstore_api", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{}, true}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereAndNobodyConsumesItsGraph_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)

	this.assertSubgraphDeleted("petstore_api")
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereWithAnotherNewestVersionInItsGraph_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")

	this.assertSubgraphDeleted("petstore_reviews")
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereWithAnotherRunningVersionInItsGraph_IsDeleted() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL, "production")
	this.publishForDeleteSubgraph("petstore_api", "2.0.0", deleteSubgraphProvidesNoGraph)
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")

	this.assertSubgraphDeleted("petstore_reviews")
}

func (this *IntegrationSuite) TestDeleteSubgraph_RunningNowhereAndAnotherLeftItsGraph_IsRefused() {
	this.setUpDeleteSubgraph("petstore_api", "petstore_reviews", "petstore_web")
	this.publishSubgraphForDeleteSubgraph("petstore_api", "1.0.0", deleteSubgraphAPISDL)
	this.publishForDeleteSubgraph("petstore_api", "2.0.0", deleteSubgraphProvidesNoGraph, "production")
	this.publishSubgraphForDeleteSubgraph("petstore_reviews", "1.0.0", deleteSubgraphReviewsSDL)
	this.publishForDeleteSubgraph("petstore_web", "1.0.0", deleteSubgraphReadsReviews, "production")

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphBlockers{
		Dependents:   []deleteSubgraphDependent{{"petstore_web", []string{"production"}, true}},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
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

	this.assertSubgraphRefused("petstore_reviews", deleteSubgraphBlockers{
		Dependents: []deleteSubgraphDependent{
			{"petstore_admin", []string{}, true},
			{"petstore_web", []string{"staging", "production"}, true},
		},
		BrokenGraphs: []deleteSubgraphBrokenGraph{},
	})
}
