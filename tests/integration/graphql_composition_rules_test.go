package integration_test

import (
	"encoding/json"
	"html"
	"net/http"
	"regexp"
)

const compositionRulesLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@external", "@override", "@interfaceObject", "@provides"])
`

const compositionRulesAPISDL = compositionRulesLink + `
type Query {
  pet(id: ID!): Pet
  animals: [Animal!]!
}

interface Named {
  name: String!
}

type Pet implements Named @key(fields: "id") {
  id: ID!
  name: String! @shareable
  tag: String!
}

interface Animal @key(fields: "id") {
  id: ID!
}

type Dog implements Animal @key(fields: "id") {
  id: ID!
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

// The graph of petstore_api 1.4.0 and petstore_reviews 2.0.0 composes, and petstore_web 3.0.0 reads it.
func (this *IntegrationSuite) deployComposingGraphForCompositionRules() {
	this.mustPostForCompositionRules("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_reviews", "petstore_web"} {
		this.mustPostForCompositionRules("/api/participants", `{"participant":"`+participant+`"}`)
	}

	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_api", "1.4.0", compositionRulesGraphFile(), contractFragment{"api.graphqls", compositionRulesAPISDL}))
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_reviews", "2.0.0", compositionRulesGraphFile(), contractFragment{"reviews.graphqls", compositionRulesReviewsSDL}))
	this.mustPostForCompositionRules("/api/contracts", this.publishBody("petstore_web", "3.0.0", contractFragment{"web.yaml", compositionRulesWebContract}))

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
	this.deployComposingGraphForCompositionRules()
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

// A subgraph rule refuses petstore_reviews' SDL itself: publish and validate answer the violation, and nothing is
// written.
func (this *IntegrationSuite) assertSubgraphRuleForCompositionRules(sdl, violation string) {
	this.deployComposingGraphForCompositionRules()
	candidate := compositionRulesReviews(sdl)
	expected := `{"message":"contract validation failed","violations":[` + violation + `]}`

	status, body := this.post("/api/contracts", this.publishBody("petstore_reviews", "2.1.0", candidate...))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(expected, body)

	status, body = this.validateForCompositionRules(candidate)
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(expected, body)

	this.Equal(3, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestCompositionRules_AnInterfaceObjectsSubgraphDefiningAnImplementation_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(func(string) string {
		return `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
}

type Animal @key(fields: "id") @interfaceObject {
  id: ID!
  rating: Int
}

type Dog @key(fields: "id") {
  id: ID!
}
`
	}, func(version string) string {
		return "petstore_reviews " + version + " marks Animal @interfaceObject, but defines its implementation Dog"
	})
}

func (this *IntegrationSuite) TestCompositionRules_AnInterfaceObjectWithoutAKey_IsRefused() {
	this.assertSubgraphRuleForCompositionRules(`
type Query {
  topAnimal: Animal
}

type Animal @interfaceObject {
  id: ID!
}
`, `{"code":"federation.interface_object_usage_error","path":"Animal","source":"reviews.graphqls","details":{}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AProvidedExternalOfAFieldItsOwnerDoesNotShare_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(func(string) string {
		return `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
  pet: Pet @provides(fields: "tag")
}

type Pet @key(fields: "id") {
  id: ID!
  tag: String! @external
}
`
	}, func(version string) string {
		return "petstore_api 1.4.0 and petstore_reviews " + version + " both resolve Pet.tag without @shareable"
	})
}

func (this *IntegrationSuite) TestCompositionRules_AShareableRepeatedOnAField_IsRefused() {
	this.assertSubgraphRuleForCompositionRules(`
type Query {
  review(id: ID!): String @shareable @shareable
}
`, `{"code":"federation.invalid_shareable_usage","path":"Query.review","source":"reviews.graphqls","details":{"reason":"repeated"}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AnExternalOfAnotherType_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(func(string) string {
		return `
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  body: String!
  pet: Pet @provides(fields: "name")
}

type Pet @key(fields: "id") {
  id: ID!
  name: Int @external
}
`
	}, func(version string) string {
		return "petstore_reviews " + version + " marks Pet.name @external as Int, but petstore_api 1.4.0 resolves it as String!"
	})
}

func (this *IntegrationSuite) TestCompositionRules_AnExternalNoDirectiveUses_IsRefused() {
	this.assertSubgraphRuleForCompositionRules(`
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String! @external
}
`, `{"code":"federation.external_unused","path":"Pet.name","source":"reviews.graphqls","details":{}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AnInterfaceKeyResolvableInASubgraphLackingAnImplementation_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(func(string) string {
		return `
type Query {
  review(id: ID!): Review
  cats: [Cat!]!
}

type Review {
  id: ID!
  body: String!
}

interface Animal @key(fields: "id", resolvable: false) {
  id: ID!
}

type Cat implements Animal @key(fields: "id", resolvable: false) {
  id: ID!
}
`
	}, func(string) string {
		return "petstore_api 1.4.0 has a resolvable @key on Animal, but doesn't define its implementation Cat"
	})
}

func (this *IntegrationSuite) TestCompositionRules_AKeySelectingAFieldWithArguments_IsRefused() {
	this.assertSubgraphRuleForCompositionRules(`
type Query {
  review(id: ID!): Review
}

type Review @key(fields: "body") {
  id: ID!
  body(locale: String): String!
}
`, `{"code":"federation.key_fields_has_args","path":"Review","source":"reviews.graphqls","details":{"directive":"key","fields":"body","field":"Review.body"}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AProvidesOfAFieldTheSubgraphResolves_IsRefused() {
	this.assertSubgraphRuleForCompositionRules(`
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  pet: Pet @provides(fields: "name")
}

type Pet @key(fields: "id") {
  id: ID!
  name: String! @shareable
}
`, `{"code":"federation.provides_fields_missing_external","path":"Review.pet","source":"reviews.graphqls","details":{"directive":"provides","fields":"name","field":"Pet.name"}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AnOverrideOfAFieldTheSubgraphMarksExternal_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(func(string) string {
		return `
type Query {
  review(id: ID!): Review
  topPet: Pet @provides(fields: "name")
}

type Review {
  id: ID!
  body: String!
}

type Pet @key(fields: "id") {
  id: ID!
  name: String! @external @override(from: "petstore_api")
}
`
	}, func(version string) string {
		return "petstore_reviews " + version + " overrides Pet.name, which it marks @external"
	})
}

func (this *IntegrationSuite) TestCompositionRules_AnOverrideOnAnInterfaceObjectsField_IsRefused() {
	this.assertSubgraphRuleForCompositionRules(`
type Query {
  review(id: ID!): String
}

type Animal @key(fields: "id") @interfaceObject {
  id: ID!
  name: String @override(from: "petstore_api")
}
`, `{"code":"federation.override_collision_with_another_directive","path":"Animal.name","source":"reviews.graphqls","details":{"directive":"interfaceObject"}}`)
}

func (this *IntegrationSuite) TestCompositionRules_AnImplementationLackingAFieldOfItsInterface_DoesNotCompose() {
	this.assertGraphRuleForCompositionRules(func(string) string {
		return `
type Query {
  review(id: ID!): Review
  owners: [Owner!]!
}

type Review {
  id: ID!
  body: String!
}

interface Named {
  name: String!
  nickname: String
}

type Owner implements Named @key(fields: "id") {
  id: ID!
  name: String!
  nickname: String
}
`
	}, func(version string) string {
		return "Pet implements Named in petstore_api 1.4.0, but has no field nickname, which Named has in petstore_reviews " + version
	})
}

func (this *IntegrationSuite) TestCompositionRules_AMergedDirectiveOnAnExternal_IsRefused() {
	this.assertSubgraphRuleForCompositionRules(`
type Query {
  review(id: ID!): Review
}

type Review {
  id: ID!
  pet: Pet @provides(fields: "name")
}

type Pet @key(fields: "id") {
  id: ID!
  name: String! @external @deprecated
}
`, `{"code":"federation.merged_directive_application_on_external","path":"Pet.name","source":"reviews.graphqls","details":{"directive":"@deprecated"}}`)
}
