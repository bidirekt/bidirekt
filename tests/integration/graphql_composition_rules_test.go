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

const compositionRulesWebContract = `consumes:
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
	return contractFragment{"graph.yaml", "provides:\n  graphql:\n    graph: petstore_graph\n"}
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
func (this *IntegrationSuite) assertGraphRuleForCompositionRules(sdl, cause func(version string) string) {
	this.assertGraphRuleOverAPIForCompositionRules(compositionRulesAPISDL, sdl, cause)
}

func (this *IntegrationSuite) assertGraphRuleOverAPIForCompositionRules(apiSDL string, sdl, cause func(version string) string) {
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
		this.Contains(production, `<td data-l="Subgraph"><a class="name" href="/participants/`+participant+`">`+participant+`</a></td>
        <td data-l="Version"><a class="ver" href="/participants/`+participant+`/versions/`+version+`">`+version+`</a></td>`)
	}
	this.Contains(production, `<ul class="list errors">
    <li>`+html.EscapeString(cause("2.1.0"))+`</li>
  </ul>`)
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

func (this *IntegrationSuite) TestCompositionRules_ARequiresOfAFieldNoKeyLeadsTo_DoesNotCompose() {
	this.assertGraphRuleOverAPIForCompositionRules(compositionRulesLink+`
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String!
  weight: Int
}
`, func(string) string {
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
  weight: Int @external
  shippingCost: Int @requires(fields: "weight")
}
`
	}, func(version string) string {
		return `query pet.shippingCost can't be resolved: no resolvable @key leads from petstore_reviews ` + version + ` to what its @requires(fields: "weight") selects on Pet`
	})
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

func (this *IntegrationSuite) TestCompositionRules_AFieldReachedWithoutTheContextItsArgumentReads_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(func(string) string {
		return `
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
`
	}, func(version string) string {
		return "query pet.summary can't be resolved: petstore_reviews " + version + " fills an argument of Pet.summary from the context review, which no type above it in the query sets"
	})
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

func (this *IntegrationSuite) TestCompositionRules_AContextWhoseSelectionNoKeyLeadsTo_DoesNotCompose() {
	this.assertGraphRuleOverAPIForCompositionRules(compositionRulesLink+`
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String!
}
`, func(string) string {
		return `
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
`
	}, func(version string) string {
		return `query pet.review.summary can't be resolved: no resolvable @key leads from petstore_reviews ` + version + ` to what its @fromContext(field: "$pet { name }") selects on Pet`
	})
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

func (this *IntegrationSuite) TestCompositionRules_ALabelledOverrideFromASubgraphNoKeyLeadsTo_DoesNotCompose() {
	this.assertGraphRuleOverAPIForCompositionRules(compositionRulesNullableNameAPISDL, func(string) string {
		return `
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
`
	}, func(version string) string {
		return "query pet.name can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews " + version + " on Pet"
	})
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
	this.assertGraphRuleOverAPIForCompositionRules(compositionRulesGreetingAPISDL("String!"), func(string) string {
		return compositionRulesContextualGreetingSDL
	}, func(version string) string {
		return "petstore_api 1.4.0 requires Pet.greeting(name:), which petstore_reviews " + version + " fills from a context with @fromContext"
	})
}

func compositionRulesGreetingWebContract(greeting string) string {
	return `consumes:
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
