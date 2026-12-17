package integration_test

import (
	"encoding/json"
	"html"
	"net/http"
	"regexp"
)

const compositionRulesLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.8", import: ["@key", "@external", "@override", "@requires", "@context", "@fromContext"])
`

const compositionRulesAPISDL = compositionRulesLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
}
`

const compositionRulesReviewsSDL = compositionRulesLink + `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
}
`

const compositionRulesWebContract = `contract: bidirekt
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

type compositionRulesCheck struct {
	Deployable bool            `json:"deployable"`
	Results    json.RawMessage `json:"results"`
}

func compositionRulesGraphFile() contractFragment {
	return contractFragment{"graph.yaml", "contract: bidirekt\nprovides:\n  graphql:\n    graph: petstore_graph\n"}
}

func compositionRulesReviews(sdl string) []contractFragment {
	return []contractFragment{compositionRulesGraphFile(), {"reviews.graphqls", compositionRulesLink + sdl}}
}

func (this *IntegrationSuite) mustPostForCompositionRules(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) deployForCompositionRules(participant, version string) {
	this.mustPostForCompositionRules("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
}

// The graph of petstore_api 1.4.0, published with the SDL given, and petstore_reviews 2.0.0 composes, and
// petstore_web 3.0.0 reads it with the contract given.
func (this *IntegrationSuite) deployComposingGraphForCompositionRules(apiSDL, webContract string) {
	this.mustPostForCompositionRules("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_reviews", "petstore_web"} {
		this.mustPostForCompositionRules("/api/participants", `{"participant":"`+participant+`"}`)
	}

	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_api", "1.4.0", compositionRulesGraphFile(), contractFragment{"api.graphqls", apiSDL}))
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_reviews", "2.0.0", compositionRulesGraphFile(), contractFragment{"reviews.graphqls", compositionRulesReviewsSDL}))
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", webContract}))

	for participant, version := range map[string]string{"petstore_api": "1.4.0", "petstore_reviews": "2.0.0", "petstore_web": "3.0.0"} {
		this.deployForCompositionRules(participant, version)
	}
}

func (this *IntegrationSuite) validateForCompositionRules(fragments []contractFragment) (status int, body string) {
	requestBody, err := json.Marshal(struct {
		Participant string             `json:"participant"`
		Environment string             `json:"environment"`
		Contracts   []contractFragment `json:"contracts"`
	}{"petstore_reviews", "production", fragments})
	this.Require().NoError(err)

	return this.post("/api/contracts/validate", string(requestBody))
}

func (this *IntegrationSuite) checkForCompositionRules(status int, body string) compositionRulesCheck {
	this.Require().Equal(http.StatusOK, status, body)

	var check compositionRulesCheck
	this.Require().NoError(json.Unmarshal([]byte(body), &check))

	return check
}

func compositionRulesNotComposable(cause string) string {
	quoted, _ := json.Marshal(cause)

	return `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"pet": {"returns": [
			{"reason": "provider_graph_not_composable", "role": "provider", "details": {"graph": "petstore_graph", "cause": ` + string(quoted) + `, "causes": ` + string(quoted) + `}}
		]}}}
	}}`
}

// A graph rule refuses the graph petstore_reviews 2.1.0 makes: can-i-deploy and validate answer it as the cause of
// the graph petstore_web reads, and once deployed, the graph's page lists it under its members.
func (this *IntegrationSuite) assertGraphRuleForCompositionRules(apiSDL string, sdl, cause func(version string) string) {
	this.deployComposingGraphForCompositionRules(apiSDL, compositionRulesWebContract)
	candidate := compositionRulesReviews(sdl("2.1.0"))
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_reviews", "2.1.0", candidate...))

	canIDeploy := this.checkForCompositionRules(this.post("/api/can-i-deploy", `{"participant":"petstore_reviews","version":"2.1.0","environment":"production"}`))
	this.False(canIDeploy.Deployable)
	this.JSONEq(compositionRulesNotComposable(cause("2.1.0")), string(canIDeploy.Results))

	validate := this.checkForCompositionRules(this.validateForCompositionRules(candidate))
	this.False(validate.Deployable)
	this.JSONEq(compositionRulesNotComposable(cause("(local candidate)")), string(validate.Results))

	this.deployForCompositionRules("petstore_reviews", "2.1.0")
	status, _, page := this.getPage("/graphs/petstore_graph", this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status, page)

	production := regexp.MustCompile(`(?s)<section class="sheet">\s*<div class="sheet-head"><h2 class="h2"><a class="name" href="/environments/\d+">production</a></h2>.*?</section>`).FindString(page)
	this.Contains(production, `<span class="badge no">`)
	for participant, version := range map[string]string{"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"} {
		this.Contains(production, `<td><a class="name" href="/participants/`+participant+`">`+participant+`</a></td>
        <td><a class="ver" href="/participants/`+participant+`/versions/`+version+`">`+version+`</a></td>`)
	}
	this.Contains(production, `<ul class="list errors">
    <li>`+html.EscapeString(cause("2.1.0"))+`</li>
  </ul>`)
}

const compositionRulesIDOnlyWebContract = `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {id: {type: string}}}
`

// compositionRulesLeftOut is a field petstore_reviews 2.1.0 makes the graph leave out of a root field, and petstore_app
// 4.0.0 reads through that root field.
type compositionRulesLeftOut struct {
	apiSDL      string
	reviewsSDL  string
	appContract string
	rootField   string
	coordinate  string
	cause       func(version string) string
	// appResults are what petstore_app's own check answers, reviewsResults what petstore_reviews' check answers.
	appResults     string
	reviewsResults string
}

// The graph still composes: petstore_reviews' check can break only petstore_app, which reads the field left out, never
// petstore_web, which doesn't; once deployed, petstore_app's own check breaks on it, petstore_web stays deployable,
// and the graph's page lists the field under what it leaves out.
func (this *IntegrationSuite) assertLeftOutForCompositionRules(leftOut compositionRulesLeftOut) {
	this.deployComposingGraphForCompositionRules(leftOut.apiSDL, compositionRulesIDOnlyWebContract)
	this.mustPostForCompositionRules("/api/participants", `{"participant":"petstore_app"}`)
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_app", "4.0.0", contractFragment{"app.yaml", leftOut.appContract}))
	this.deployForCompositionRules("petstore_app", "4.0.0")

	candidate := compositionRulesReviews(leftOut.reviewsSDL)
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_reviews", "2.1.0", candidate...))

	canIDeploy := this.checkForCompositionRules(this.post("/api/can-i-deploy", `{"participant":"petstore_reviews","version":"2.1.0","environment":"production"}`))
	this.JSONEq(leftOut.reviewsResults, string(canIDeploy.Results))

	validate := this.checkForCompositionRules(this.validateForCompositionRules(candidate))
	this.Equal(canIDeploy.Deployable, validate.Deployable)
	this.JSONEq(leftOut.reviewsResults, string(validate.Results))

	this.deployForCompositionRules("petstore_reviews", "2.1.0")

	app := this.checkForCompositionRules(this.post("/api/can-i-deploy", `{"participant":"petstore_app","version":"4.0.0","environment":"production"}`))
	this.False(app.Deployable)
	this.JSONEq(leftOut.appResults, string(app.Results))

	web := this.checkForCompositionRules(this.post("/api/can-i-deploy", `{"participant":"petstore_web","version":"3.0.0","environment":"production"}`))
	this.True(web.Deployable, string(web.Results))

	status, _, page := this.getPage("/graphs/petstore_graph", this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status, page)

	production := regexp.MustCompile(`(?s)<section class="sheet">\s*<div class="sheet-head"><h2 class="h2"><a class="name" href="/environments/\d+">production</a></h2>.*?</section>`).FindString(page)
	this.Contains(production, `<span class="badge yes">`)
	this.Contains(production, `<h3 class="h2">Left out of the graph</h3>`)
	this.Contains(production, `<li><span class="mono">`+leftOut.coordinate+`</span><span class="muted">through `+leftOut.rootField+`</span><span>`+html.EscapeString(leftOut.cause("2.1.0"))+`</span></li>`)
}

func compositionRulesAppContract(pet, schemas string) string {
	return `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {id: {type: string}, ` + pet + `}}
` + schemas
}

// The graph composes once petstore_reviews 2.1.0 is deployed: can-i-deploy and validate answer petstore_web's verdict
// on it.
func (this *IntegrationSuite) assertWebVerdictForCompositionRules(apiSDL, sdl string, deployable bool, results string) {
	this.assertWebVerdictOfContractForCompositionRules(apiSDL, sdl, compositionRulesWebContract, deployable, results)
}

func (this *IntegrationSuite) assertWebVerdictOfContractForCompositionRules(apiSDL, sdl, webContract string, deployable bool, results string) {
	this.deployComposingGraphForCompositionRules(apiSDL, webContract)
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_reviews", "2.1.0", compositionRulesReviews(sdl)...))
	this.deployForCompositionRules("petstore_reviews", "2.1.0")

	canIDeploy := this.checkForCompositionRules(this.post("/api/can-i-deploy", `{"participant":"petstore_web","version":"3.0.0","environment":"production"}`))
	this.Equal(deployable, canIDeploy.Deployable)
	this.JSONEq(results, string(canIDeploy.Results))

	requestBody, err := json.Marshal(struct {
		Participant string             `json:"participant"`
		Environment string             `json:"environment"`
		Contracts   []contractFragment `json:"contracts"`
	}{"petstore_web", "production", []contractFragment{{"web.yaml", webContract}}})
	this.Require().NoError(err)

	validate := this.checkForCompositionRules(this.post("/api/contracts/validate", string(requestBody)))
	this.Equal(deployable, validate.Deployable)
	this.JSONEq(results, string(validate.Results))
}

func (this *IntegrationSuite) TestCompositionRules_ARequiresOfAFieldNoKeyLeadsTo_LeavesTheFieldOutOfThatRootField() {
	this.assertLeftOutForCompositionRules(compositionRulesLeftOut{apiSDL: compositionRulesLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String!
  weight: Int
}
`, reviewsSDL: `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
}

type Pet @key(fields: "id") {
  id: ID!
  weight: Int @external
  shippingCost: Int @requires(fields: "weight")
}
`, appContract: compositionRulesAppContract("shippingCost: {type: integer, nullable: true}", ""), rootField: "Query.pet", coordinate: "Pet.shippingCost", cause: func(version string) string {
		return `query pet.shippingCost can't be resolved: no resolvable @key leads from petstore_reviews ` + version + ` to what its @requires(fields: "weight") selects on Pet`
	}, appResults: `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"},
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$.shippingCost", "propertyType": "Int", "consumerField": "Pet.shippingCost"}}
		]}}}
	}}`,
		reviewsResults: `{"petstore_app": {"deployable": true, "participantVersion": "4.0.0"}, "petstore_web": {"deployable": true, "participantVersion": "3.0.0"}}`})
}

func (this *IntegrationSuite) TestCompositionRules_ARequiresOfAFieldAKeyLeadsTo_Composes() {
	this.assertWebVerdictForCompositionRules(compositionRulesLink+`
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
  weight: Int
}
`, `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
}

type Pet @key(fields: "id") {
  id: ID!
  weight: Int @external
  shippingCost: Int @requires(fields: "weight")
}
`, true, `{"petstore_graph": {"deployable": true, "members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"}}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AFieldReachedWithoutTheContextItsArgumentReads_LeavesTheFieldOutOfThatRootField() {
	this.assertLeftOutForCompositionRules(compositionRulesLeftOut{apiSDL: compositionRulesAPISDL, reviewsSDL: `
type Query {
  review(id: ID!): Review
}

type Review @context(name: "review") {
  id: ID!
  body: String!
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  summary(body: String @fromContext(field: "$review { body }")): String
}
`, appContract: compositionRulesAppContract("summary: {type: string, nullable: true}", ""), rootField: "Query.pet", coordinate: "Pet.summary", cause: func(version string) string {
		return "query pet.summary can't be resolved: petstore_reviews " + version + " fills an argument of Pet.summary from the context review, which no type above it in the query sets"
	}, appResults: `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"},
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$.summary", "propertyType": "String", "consumerField": "Pet.summary"}}
		]}}}
	}}`,
		reviewsResults: `{"petstore_app": {"deployable": true, "participantVersion": "4.0.0"}, "petstore_web": {"deployable": true, "participantVersion": "3.0.0"}}`})
}

func (this *IntegrationSuite) TestCompositionRules_AFieldReachedOnlyBelowTheContextItsArgumentReads_Composes() {
	this.assertWebVerdictForCompositionRules(compositionRulesAPISDL, `
type Query {
  review(id: ID!): Review
}

type Review @context(name: "review") {
  id: ID!
  body: String!
  author: Author
}

type Author {
  name: String
  summary(body: String @fromContext(field: "$review { body }")): String
}
`, true, `{"petstore_graph": {"deployable": true, "members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"}}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AContextWhoseSelectionNoKeyLeadsTo_LeavesTheFieldOutOfThatRootField() {
	this.assertLeftOutForCompositionRules(compositionRulesLeftOut{apiSDL: compositionRulesLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String!
}
`, reviewsSDL: `
type Pet @key(fields: "id") @context(name: "pet") {
  id: ID!
  name: String! @external
  review: Review
}

type Review {
  id: ID!
  body: String!
  summary(name: String @fromContext(field: "$pet { name }")): String
}
`, appContract: compositionRulesAppContract("review: {ref: Review, nullable: true}", "  Review: {type: object, properties: {summary: {type: string, nullable: true}}}\n"), rootField: "Query.pet", coordinate: "Review.summary", cause: func(version string) string {
		return `query pet.review.summary can't be resolved: no resolvable @key leads from petstore_reviews ` + version + ` to what its @fromContext(field: "$pet { name }") selects on Pet`
	}, appResults: `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"},
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$.review.summary", "propertyType": "String", "consumerField": "Review.summary"}}
		]}}}
	}}`,
		reviewsResults: `{
		"petstore_app": {
			"deployable": false,
			"participantVersion": "4.0.0",
			"operations": {"query": {"pet": {"returns": [
				{"reason": "property_missing_in_provider", "role": "provider", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$.review.summary", "propertyType": "String", "consumerField": "Review.summary", "graph": "petstore_graph"}}
			]}}}
		},
		"petstore_web": {"deployable": true, "participantVersion": "3.0.0"}
	}`})
}

const compositionRulesNullableNameAPISDL = compositionRulesLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String
}
`

func compositionRulesOverridingName(override string) string {
	return `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
}

type Pet @key(fields: "id") {
  id: ID!
  name: String! ` + override + `
}
`
}

func (this *IntegrationSuite) TestCompositionRules_ALabelledOverrideToANonNullType_LeavesTheFieldNullableForTheConsumer() {
	this.assertWebVerdictForCompositionRules(compositionRulesNullableNameAPISDL, compositionRulesOverridingName(`@override(from: "petstore_api", label: "percent(50)")`), false, `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"},
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_nullable_in_provider_not_nullable_in_consumer", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$.name", "propertyType": "String!", "consumerField": "Pet.name", "providerField": "Pet.name"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCompositionRules_ALabelledOverrideFromASubgraphNoKeyLeadsTo_LeavesTheFieldOutOfThatRootField() {
	this.assertLeftOutForCompositionRules(compositionRulesLeftOut{apiSDL: compositionRulesNullableNameAPISDL, reviewsSDL: `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String @override(from: "petstore_api", label: "percent(50)")
}
`, appContract: compositionRulesAppContract("name: {type: string, nullable: true}", ""), rootField: "Query.pet", coordinate: "Pet.name", cause: func(version string) string {
		return "query pet.name can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews " + version + " on Pet"
	}, appResults: `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"},
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$.name", "propertyType": "String", "consumerField": "Pet.name"}}
		]}}}
	}}`,
		reviewsResults: `{
		"petstore_app": {
			"deployable": false,
			"participantVersion": "4.0.0",
			"operations": {"query": {"pet": {"returns": [
				{"reason": "property_missing_in_provider", "role": "provider", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$.name", "propertyType": "String", "consumerField": "Pet.name", "graph": "petstore_graph"}}
			]}}}
		},
		"petstore_web": {"deployable": true, "participantVersion": "3.0.0"}
	}`})
}

func (this *IntegrationSuite) TestCompositionRules_AnOverrideWithoutALabelToANonNullType_GivesTheConsumerTheNonNullField() {
	this.assertWebVerdictForCompositionRules(compositionRulesNullableNameAPISDL, compositionRulesOverridingName(`@override(from: "petstore_api")`), true, `{"petstore_graph": {"deployable": true, "members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"}}}`)
}

const compositionRulesContextualGreetingSDL = `
type Query {
  review(id: ID!): Review
}

type Review @context(name: "review") {
  id: ID!
  body: String!
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  greeting(name: String @fromContext(field: "$review { body }")): String
}
`

func compositionRulesGreetingAPISDL(argument string) string {
	return compositionRulesLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
  greeting(name: ` + argument + `): String
}
`
}

func (this *IntegrationSuite) TestCompositionRules_AnArgumentContextualInOneSubgraphAndRequiredInAnother_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(compositionRulesGreetingAPISDL("String!"), func(string) string {
		return compositionRulesContextualGreetingSDL
	}, func(version string) string {
		return "petstore_api 1.4.0 requires Pet.greeting(name:), which petstore_reviews " + version + " fills from a context with @fromContext"
	})
}

func compositionRulesGreetingWebContract(greeting string) string {
	return `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {id: {type: string}, greeting: ` + greeting + `}}
  GreetingArgs: {type: object, properties: {name: {type: string, nullable: true}}}
`
}

func (this *IntegrationSuite) TestCompositionRules_AnArgumentContextualInOneSubgraphAndOptionalInAnother_BreaksTheConsumerSendingIt() {
	this.assertWebVerdictOfContractForCompositionRules(compositionRulesGreetingAPISDL("String"), compositionRulesContextualGreetingSDL,
		compositionRulesGreetingWebContract("{type: string, nullable: true, arguments: GreetingArgs}"), false, `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"},
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$.greeting", "argument": "name", "propertyType": "String", "consumerField": "GreetingArgs.name"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AnArgumentContextualInOneSubgraphAndOptionalInAnother_LeavesTheConsumerNotSendingItDeployable() {
	this.assertWebVerdictOfContractForCompositionRules(compositionRulesGreetingAPISDL("String"), compositionRulesContextualGreetingSDL,
		compositionRulesGreetingWebContract("{type: string, nullable: true}"), true, `{"petstore_graph": {"deployable": true, "members": {"petstore_api": "1.4.0", "petstore_reviews": "2.1.0"}}}`)
}

const compositionRulesPetBehindAKeyNotResolvableSDL = compositionRulesLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String!
}
`

const compositionRulesReviewsOfPetsSDL = compositionRulesLink + `
type Query {
  reviews: [Review!]!
}

type Review {
  body: String!
  pet: Pet!
}

type Pet @key(fields: "id") {
  id: ID!
}
`

const compositionRulesPetNameContract = `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {name: {type: string}}}
`

func compositionRulesReviewedPetContract(pet string) string {
	return `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        reviews: {returns: Reviews}
schemas:
  Reviews: {type: array, items: {ref: Review}}
  Review: {type: object, properties: {pet: {ref: Pet}}}
  Pet: {type: object, properties: {` + pet + `}}
`
}

// deployGraphForCompositionRules deploys petstore_api 1.4.0 and petstore_reviews 2.0.0, published with the SDLs given,
// and each consumer, version 1.0.0, with its contract.
func (this *IntegrationSuite) deployGraphForCompositionRules(apiSDL, reviewsSDL string, consumers map[string]string) {
	this.mustPostForCompositionRules("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_reviews"} {
		this.mustPostForCompositionRules("/api/participants", `{"participant":"`+participant+`"}`)
	}

	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_api", "1.4.0", compositionRulesGraphFile(), contractFragment{"api.graphqls", apiSDL}))
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_reviews", "2.0.0", compositionRulesGraphFile(), contractFragment{"reviews.graphqls", reviewsSDL}))
	this.deployForCompositionRules("petstore_api", "1.4.0")
	this.deployForCompositionRules("petstore_reviews", "2.0.0")

	for consumer, contract := range consumers {
		this.mustPostForCompositionRules("/api/participants", `{"participant":"`+consumer+`"}`)
		this.mustPostForCompositionRules("/api/contracts", this.publishBody(consumer, "1.0.0", contractFragment{"contract.yaml", contract}))
		this.deployForCompositionRules(consumer, "1.0.0")
	}
}

func (this *IntegrationSuite) canIDeployForCompositionRules(participant string) compositionRulesCheck {
	return this.checkForCompositionRules(this.post("/api/can-i-deploy", `{"participant":"`+participant+`","version":"1.0.0","environment":"production"}`))
}

const compositionRulesDeployableGraph = `{"petstore_graph": {"deployable": true, "members": {"petstore_api": "1.4.0", "petstore_reviews": "2.0.0"}}}`

func (this *IntegrationSuite) TestCompositionRules_AFieldOneRootFieldCannotReach_BreaksOnlyTheConsumerReadingItThroughThatRootField() {
	this.deployGraphForCompositionRules(compositionRulesPetBehindAKeyNotResolvableSDL, compositionRulesReviewsOfPetsSDL, map[string]string{
		"petstore_web":  compositionRulesPetNameContract,
		"petstore_feed": compositionRulesReviewedPetContract("id: {type: string}"),
		"petstore_app":  compositionRulesReviewedPetContract("name: {type: string}"),
	})

	for _, consumer := range []string{"petstore_web", "petstore_feed"} {
		check := this.canIDeployForCompositionRules(consumer)
		this.True(check.Deployable, consumer)
		this.JSONEq(compositionRulesDeployableGraph, string(check.Results), consumer)
	}

	app := this.canIDeployForCompositionRules("petstore_app")
	this.False(app.Deployable)
	this.JSONEq(`{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.0.0"},
		"operations": {"query": {"reviews": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$[].pet.name", "propertyType": "String!", "consumerField": "Pet.name"}}
		]}}}
	}}`, string(app.Results))
}

func (this *IntegrationSuite) TestCompositionRules_AFieldServedAtOneReachOfItsTypeUnderARootField_BreaksOnlyWhereNoReachServesIt() {
	this.deployGraphForCompositionRules(compositionRulesPetBehindAKeyNotResolvableSDL, compositionRulesLink+`
type Query {
  reviews: [Review!]!
}

type Review {
  body: String!
  pet: Pet!
}

type Pet @key(fields: "id") {
  id: ID!
  reviews: [Review!]!
}
`, map[string]string{
		"petstore_web": compositionRulesPetNameContract,
		"petstore_feed": `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {reviews: {type: array, items: {ref: Review}}}}
  Review: {type: object, properties: {pet: {ref: ReviewedPet}}}
  ReviewedPet: {type: object, properties: {name: {type: string}}}
`,
		"petstore_app": compositionRulesReviewedPetContract("name: {type: string}"),
	})

	for _, consumer := range []string{"petstore_web", "petstore_feed"} {
		check := this.canIDeployForCompositionRules(consumer)
		this.True(check.Deployable, consumer)
		this.JSONEq(compositionRulesDeployableGraph, string(check.Results), consumer)
	}

	app := this.canIDeployForCompositionRules("petstore_app")
	this.False(app.Deployable)
	this.JSONEq(`{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.0.0"},
		"operations": {"query": {"reviews": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_app", "providerName": "petstore_graph", "property": "$[].pet.name", "propertyType": "String!", "consumerField": "Pet.name"}}
		]}}}
	}}`, string(app.Results))
}

func (this *IntegrationSuite) TestCompositionRules_ARootFieldReadingAContextNoTypeAboveSets_IsNotFoundInTheGraph() {
	this.deployGraphForCompositionRules(compositionRulesAPISDL, compositionRulesLink+`
type Query {
  review(id: ID!): Review
  summary(body: String @fromContext(field: "$review { body }")): String
}

type Review @context(name: "review") {
  id: ID!
  body: String!
}
`, map[string]string{
		"petstore_web": compositionRulesPetNameContract,
		"petstore_app": `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        summary: {returns: Summary}
schemas:
  Summary: {type: string, nullable: true}
`,
	})

	this.JSONEq(compositionRulesDeployableGraph, string(this.canIDeployForCompositionRules("petstore_web").Results))

	app := this.canIDeployForCompositionRules("petstore_app")
	this.False(app.Deployable)
	this.JSONEq(`{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0", "petstore_reviews": "2.0.0"},
		"operations": {"query": {"summary": {"returns": [
			{"reason": "provider_resource_not_found", "role": "consumer"}
		]}}}
	}}`, string(app.Results))
}
