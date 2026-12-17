package integration_test

import (
	"encoding/json"
	"net/http"
	"strings"
)

const namedTypeAPISDL = `scalar DateTime
scalar Instant

type Query {
  pet(id: ID!): Pet
  pets(ids: [ID!]!): [Pet!]!
  near(id: ID): Pet
  node(id: ID!): Node
}

type Mutation {
  addPet(input: AddPetInput!): Pet
  tagPets(status: PetStatus!): [Pet!]!
}

input AddPetInput {
  name: String!
  ownerId: ID!
  age: Int
  bornAt: DateTime
}

enum PetStatus {
  AVAILABLE
  SOLD
}

interface Node {
  id: ID!
}

type Pet implements Node {
  id: ID!
  reviews(by: ID): [String!]!
}
`

const namedTypeWebContract = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
        pets: {arguments: PetsArgs, returns: TaggedPets}
        near: {arguments: NearArgs, returns: MaybeAddedPet}
        node: {arguments: PetArgs, returns: MaybeNode}
      mutation:
        addPet: {arguments: AddPetArgs, returns: MaybeAddedPet}
        tagPets: {arguments: TagPetsArgs, returns: TaggedPets}
schemas:
  PetArgs: {type: object, properties: {id: {type: scalar, name: ID}}}
  MaybeNode: {type: object, name: Node, nullable: true, properties: {id: {type: string}}}
  PetsArgs: {type: object, properties: {ids: {type: array, items: {type: scalar, name: ID}}}}
  NearArgs: {type: object, properties: {id: {type: scalar, name: ID, nullable: true}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {id: {type: string}, reviews: {type: array, items: {type: string}, arguments: ReviewsArgs}}}
  ReviewsArgs: {type: object, properties: {by: {type: scalar, name: ID}}}
  AddPetArgs: {type: object, properties: {input: {ref: NewPet}}}
  NewPet: {type: object, name: AddPetInput, properties: {name: {type: string}, ownerId: {type: scalar, name: ID}, age: {type: scalar, name: Int}, bornAt: {type: scalar, name: DateTime}}}
  MaybeAddedPet: {ref: AddedPet, nullable: true}
  AddedPet: {type: object, properties: {id: {type: string}}}
  TagPetsArgs: {type: object, properties: {status: {ref: Status}}}
  Status: {type: enum, name: PetStatus, members: [AVAILABLE]}
  TaggedPets: {type: array, items: {ref: AddedPet}}
`

const namedTypeNamelessWebContract = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
      mutation:
        addPet: {arguments: AddPetArgs, returns: MaybeAddedPet}
        tagPets: {arguments: TagPetsArgs, returns: TaggedPets}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet: {type: object, properties: {id: {type: string}}}
  AddPetArgs: {type: object, properties: {input: {ref: NewPet}}}
  NewPet: {type: object, properties: {name: {type: string}, ownerId: {type: string}}}
  MaybeAddedPet: {ref: AddedPet, nullable: true}
  AddedPet: {type: object, properties: {id: {type: string}}}
  TagPetsArgs: {type: object, properties: {status: {ref: Status}}}
  Status: {type: enum, members: [AVAILABLE]}
  TaggedPets: {type: array, items: {ref: AddedPet}}
`

const namedTypeGraphYAML = `contract: bidirekt
provides:
  graphql:
    graph: petstore_graph
`

const namedTypeLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key"])
`

const namedTypeSubgraphSDL = namedTypeLink + `
scalar DateTime

enum Status {
  AVAILABLE
  SOLD
}

input SearchInput {
  name: String
}

type Query {
  pet(id: ID!): Pet
  pets(ids: [ID!]!): [Pet!]!
  near(id: ID): Pet
  search(input: SearchInput!, status: Status!, since: DateTime!): [ID!]!
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
}
`

const namedTypeGraphWebContract = `contract: bidirekt
consumes:
  petstore_graph:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
        pets: {arguments: PetsArgs, returns: Pets}
        near: {arguments: NearArgs, returns: MaybePet}
        search: {arguments: SearchArgs, returns: Ids}
schemas:
  PetArgs: {type: object, properties: {id: {type: scalar, name: ID}}}
  PetsArgs: {type: object, properties: {ids: {type: array, items: {type: scalar, name: ID}}}}
  NearArgs: {type: object, properties: {id: {type: scalar, name: ID, nullable: true}}}
  SearchArgs: {type: object, properties: {input: {type: object, name: SearchInput, properties: {name: {type: string}}}, status: {type: enum, name: Status, members: [SOLD]}, since: {type: scalar, name: DateTime}}}
  Ids: {type: array, items: {type: string}}
  MaybePet: {ref: Pet, nullable: true}
  Pets: {type: array, items: {ref: Pet}}
  Pet: {type: object, name: Pet, properties: {name: {type: string}}}
`

type namedTypeResponse struct {
	Deployable bool            `json:"deployable"`
	Results    json.RawMessage `json:"results"`
}

func (this *IntegrationSuite) mustPostForNamedType(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) publishAndDeployForNamedType(participant, version string, fragments ...contractFragment) {
	this.mustPostForNamedType("/api/contracts", this.publishBody(participant, version, fragments...))
	this.mustPostForNamedType("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
}

func (this *IntegrationSuite) deployNamedTypeProviderAndWeb(webContract string) {
	this.mustPostForNamedType("/api/environments", `{"environment":"production"}`)
	this.mustPostForNamedType("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForNamedType("/api/participants", `{"participant":"petstore_web"}`)
	this.publishAndDeployForNamedType("petstore_api", "1.0.0", contractFragment{"schema.graphqls", namedTypeAPISDL})
	this.publishAndDeployForNamedType("petstore_web", "1.0.0", contractFragment{"web.yaml", webContract})
}

func (this *IntegrationSuite) checkForNamedType(participant, version string, fragments ...contractFragment) (canIDeploy, validate namedTypeResponse) {
	this.mustPostForNamedType("/api/contracts", this.publishBody(participant, version, fragments...))

	status, body := this.post("/api/can-i-deploy", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), &canIDeploy))

	requestBody, err := json.Marshal(struct {
		Participant string             `json:"participant"`
		Environment string             `json:"environment"`
		Contracts   []contractFragment `json:"contracts"`
	}{participant, "production", fragments})
	this.Require().NoError(err)

	status, body = this.post("/api/contracts/validate", string(requestBody))
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), &validate))

	return canIDeploy, validate
}

func (this *IntegrationSuite) assertNamedTypeCheck(participant, version string, fragments []contractFragment, deployable bool, results string) {
	canIDeploy, validate := this.checkForNamedType(participant, version, fragments...)

	this.Equal(deployable, canIDeploy.Deployable)
	this.JSONEq(results, string(canIDeploy.Results))
	this.Equal(deployable, validate.Deployable)
	this.JSONEq(results, string(validate.Results))
}

func (this *IntegrationSuite) assertNamedTypeProviderCheck(oldText, newText string, deployable bool, results string) {
	this.deployNamedTypeProviderAndWeb(namedTypeWebContract)

	candidate := strings.Replace(namedTypeAPISDL, oldText, newText, 1)
	this.Require().NotEqual(namedTypeAPISDL, candidate)

	this.assertNamedTypeCheck("petstore_api", "1.1.0", []contractFragment{{"schema.graphqls", candidate}}, deployable, results)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderChangingAnArgumentFromTheIDTheConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeProviderCheck("pet(id: ID!)", "pet(id: String!)", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"pet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "id", "consumerPropertyType": "ID!", "providerPropertyType": "String!", "consumerField": "Query.pet(id:)", "providerField": "Query.pet(id:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderChangingAnInputFieldFromTheIDTheConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeProviderCheck("ownerId: ID!", "ownerId: String!", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"mutation": {"addPet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "input.ownerId", "consumerPropertyType": "ID!", "providerPropertyType": "String!", "consumerField": "NewPet.ownerId", "providerField": "AddPetInput.ownerId"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderChangingAnArgumentFromTheIDTheConsumerDeclaresToInt_BreaksThatConsumerOnce() {
	this.assertNamedTypeProviderCheck("pet(id: ID!)", "pet(id: Int!)", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"pet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "id", "consumerPropertyType": "ID!", "providerPropertyType": "Int!", "consumerField": "Query.pet(id:)", "providerField": "Query.pet(id:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderChangingAnInputFieldFromTheIntTheConsumerDeclaresToFloat_BreaksThatConsumer() {
	this.assertNamedTypeProviderCheck("age: Int", "age: Float", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"mutation": {"addPet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "input.age", "consumerPropertyType": "Int!", "providerPropertyType": "Float", "consumerField": "NewPet.age", "providerField": "AddPetInput.age"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderRenamingACustomScalarTheConsumerDeclares_BreaksThatConsumerOnce() {
	this.assertNamedTypeProviderCheck("bornAt: DateTime", "bornAt: Instant", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"mutation": {"addPet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "input.bornAt", "consumerPropertyType": "DateTime!", "providerPropertyType": "Instant", "consumerField": "NewPet.bornAt", "providerField": "AddPetInput.bornAt"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderRenamingAnInputTheConsumerDeclares_BreaksThatConsumer() {
	this.deployNamedTypeProviderAndWeb(namedTypeWebContract)

	candidate := strings.ReplaceAll(namedTypeAPISDL, "AddPetInput", "NewPetInput")

	this.assertNamedTypeCheck("petstore_api", "1.1.0", []contractFragment{{"schema.graphqls", candidate}}, false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"mutation": {"addPet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "input", "consumerPropertyType": "AddPetInput!", "providerPropertyType": "NewPetInput!", "consumerField": "Mutation.addPet(input:)", "providerField": "Mutation.addPet(input:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderRenamingAnEnumTheConsumerDeclares_BreaksThatConsumer() {
	this.deployNamedTypeProviderAndWeb(namedTypeWebContract)

	candidate := strings.ReplaceAll(namedTypeAPISDL, "PetStatus", "AdoptionStatus")

	this.assertNamedTypeCheck("petstore_api", "1.1.0", []contractFragment{{"schema.graphqls", candidate}}, false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"mutation": {"tagPets": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "status", "consumerPropertyType": "PetStatus!", "providerPropertyType": "AdoptionStatus!", "consumerField": "Mutation.tagPets(status:)", "providerField": "Mutation.tagPets(status:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderChangingANestedFieldArgumentFromTheIDTheConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeProviderCheck("reviews(by: ID)", "reviews(by: String)", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$.reviews", "argument": "by", "consumerPropertyType": "ID!", "providerPropertyType": "String", "consumerField": "ReviewsArgs.by", "providerField": "Pet.reviews(by:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderKeepingTheNamedTypes_DoesNotBreakTheConsumer() {
	this.assertNamedTypeProviderCheck("  name: String!\n  ownerId: ID!\n", "  name: String!\n  ownerId: ID!\n  nickname: String\n", true,
		`{"petstore_web": {"deployable": true, "participantVersion": "1.0.0"}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderRenamingTypesAConsumerSendsWithoutDeclaringTheirNames_DoesNotBreakThatConsumer() {
	this.deployNamedTypeProviderAndWeb(namedTypeNamelessWebContract)

	candidate := strings.NewReplacer("AddPetInput", "NewPetInput", "PetStatus", "AdoptionStatus", "pet(id: ID!)", "pet(id: String!)").Replace(namedTypeAPISDL)

	this.assertNamedTypeCheck("petstore_api", "1.1.0", []contractFragment{{"schema.graphqls", candidate}}, true,
		`{"petstore_web": {"deployable": true, "participantVersion": "1.0.0"}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AConsumerDeclaringANameTheDeployedProviderChanged_BreaksInItsOwnCheck() {
	this.deployNamedTypeProviderAndWeb(namedTypeWebContract)
	this.publishAndDeployForNamedType("petstore_api", "1.1.0", contractFragment{"schema.graphqls", strings.Replace(namedTypeAPISDL, "pet(id: ID!)", "pet(id: String!)", 1)})

	this.assertNamedTypeCheck("petstore_web", "1.1.0", []contractFragment{{"web.yaml", namedTypeWebContract}}, false, `{"petstore_api": {
		"deployable": false,
		"participantVersion": "1.1.0",
		"operations": {"query": {"pet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "id", "consumerPropertyType": "ID!", "providerPropertyType": "String!", "consumerField": "Query.pet(id:)", "providerField": "Query.pet(id:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AConsumerNotDeclaringTheNameTheDeployedProviderChanged_DoesNotBreak() {
	this.deployNamedTypeProviderAndWeb(namedTypeNamelessWebContract)
	this.publishAndDeployForNamedType("petstore_api", "1.1.0", contractFragment{"schema.graphqls", strings.Replace(namedTypeAPISDL, "pet(id: ID!)", "pet(id: String!)", 1)})

	this.assertNamedTypeCheck("petstore_web", "1.1.0", []contractFragment{{"web.yaml", namedTypeNamelessWebContract}}, true,
		`{"petstore_api": {"deployable": true, "participantVersion": "1.1.0"}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderChangingAListArgumentFromTheIDsTheConsumerDeclares_BreaksThatConsumerOnce() {
	this.assertNamedTypeProviderCheck("pets(ids: [ID!]!)", "pets(ids: [Int!]!)", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"pets": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "ids[]", "consumerPropertyType": "ID!", "providerPropertyType": "Int!", "consumerField": "Query.pets(ids:)[]", "providerField": "Query.pets(ids:)[]"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderChangingANullableArgumentFromTheIDTheConsumerDeclaresToANonNullString_BreaksThatConsumerByTheName() {
	this.assertNamedTypeProviderCheck("near(id: ID)", "near(id: String!)", false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"near": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "id", "consumerPropertyType": "ID", "providerPropertyType": "String!", "consumerField": "Query.near(id:)", "providerField": "Query.near(id:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderRenamingAnEnumTheConsumerDeclaresAndDroppingAValueItSends_BreaksThatConsumerByTheName() {
	this.deployNamedTypeProviderAndWeb(namedTypeWebContract)

	candidate := strings.Replace(strings.ReplaceAll(namedTypeAPISDL, "PetStatus", "AdoptionStatus"), "  AVAILABLE\n", "", 1)

	this.assertNamedTypeCheck("petstore_api", "1.1.0", []contractFragment{{"schema.graphqls", candidate}}, false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"mutation": {"tagPets": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "status", "consumerPropertyType": "PetStatus!", "providerPropertyType": "AdoptionStatus!", "consumerField": "Mutation.tagPets(status:)", "providerField": "Mutation.tagPets(status:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) assertNamedTypeSubgraphCheck(oldText, newText, results string) {
	this.mustPostForNamedType("/api/environments", `{"environment":"production"}`)
	this.mustPostForNamedType("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForNamedType("/api/participants", `{"participant":"petstore_web"}`)
	this.publishAndDeployForNamedType("petstore_api", "1.4.0", contractFragment{"graph.yaml", namedTypeGraphYAML}, contractFragment{"api.graphqls", namedTypeSubgraphSDL})
	this.publishAndDeployForNamedType("petstore_web", "3.0.0", contractFragment{"web.yaml", namedTypeGraphWebContract})

	candidate := strings.ReplaceAll(namedTypeSubgraphSDL, oldText, newText)
	this.Require().NotEqual(namedTypeSubgraphSDL, candidate)

	this.assertNamedTypeCheck("petstore_api", "1.5.0", []contractFragment{{"graph.yaml", namedTypeGraphYAML}, {"api.graphqls", candidate}}, false, results)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphChangingAnArgumentFromTheIDTheGraphConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeSubgraphCheck("pet(id: ID!)", "pet(id: String!)", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"pet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "id", "consumerPropertyType": "ID!", "providerPropertyType": "String!", "consumerField": "Query.pet(id:)", "providerField": "Query.pet(id:)", "graph": "petstore_graph"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphChangingAnArgumentFromTheIDTheGraphConsumerDeclaresToInt_BreaksThatConsumerOnce() {
	this.assertNamedTypeSubgraphCheck("pet(id: ID!)", "pet(id: Int!)", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"pet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "id", "consumerPropertyType": "ID!", "providerPropertyType": "Int!", "consumerField": "Query.pet(id:)", "providerField": "Query.pet(id:)", "graph": "petstore_graph"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphChangingAListArgumentFromTheIDsTheGraphConsumerDeclares_BreaksThatConsumerOnce() {
	this.assertNamedTypeSubgraphCheck("pets(ids: [ID!]!)", "pets(ids: [Int!]!)", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"pets": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "ids[]", "consumerPropertyType": "ID!", "providerPropertyType": "Int!", "consumerField": "Query.pets(ids:)[]", "providerField": "Query.pets(ids:)[]", "graph": "petstore_graph"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphChangingANullableArgumentFromTheIDTheGraphConsumerDeclaresToANonNullString_BreaksThatConsumerByTheName() {
	this.assertNamedTypeSubgraphCheck("near(id: ID)", "near(id: String!)", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"near": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "id", "consumerPropertyType": "ID", "providerPropertyType": "String!", "consumerField": "Query.near(id:)", "providerField": "Query.near(id:)", "graph": "petstore_graph"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphRenamingAnObjectTheGraphConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeSubgraphCheck("Pet", "Animal", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {
			"pet": {"returns": [
				{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "consumerPropertyType": "Pet", "providerPropertyType": "Animal", "consumerField": "Query.pet", "providerField": "Query.pet", "graph": "petstore_graph"}}
			]},
			"pets": {"returns": [
				{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$[]", "consumerPropertyType": "Pet!", "providerPropertyType": "Animal!", "consumerField": "Query.pets[]", "providerField": "Query.pets[]", "graph": "petstore_graph"}}
			]},
			"near": {"returns": [
				{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "consumerPropertyType": "Pet", "providerPropertyType": "Animal", "consumerField": "Query.near", "providerField": "Query.near", "graph": "petstore_graph"}}
			]}
		}}
	}}`)
}

func (this *IntegrationSuite) assertNamedTypeGraphConsumerCheck(oldText, newText, results string) {
	this.mustPostForNamedType("/api/environments", `{"environment":"production"}`)
	this.mustPostForNamedType("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForNamedType("/api/participants", `{"participant":"petstore_web"}`)

	deployed := strings.ReplaceAll(namedTypeSubgraphSDL, oldText, newText)
	this.Require().NotEqual(namedTypeSubgraphSDL, deployed)

	this.publishAndDeployForNamedType("petstore_api", "1.4.0", contractFragment{"graph.yaml", namedTypeGraphYAML}, contractFragment{"api.graphqls", deployed})

	this.assertNamedTypeCheck("petstore_web", "3.0.0", []contractFragment{{"web.yaml", namedTypeGraphWebContract}}, false, results)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AGraphConsumerDeclaringANameTheDeployedSubgraphChanged_BreaksInItsOwnCheck() {
	this.assertNamedTypeGraphConsumerCheck("pet(id: ID!)", "pet(id: String!)", `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0"},
		"operations": {"query": {"pet": {"arguments": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "id", "consumerPropertyType": "ID!", "providerPropertyType": "String!", "consumerField": "Query.pet(id:)", "providerField": "Query.pet(id:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphRenamingAnEnumTheGraphConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeSubgraphCheck("Status", "AdoptionStatus", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"search": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "status", "consumerPropertyType": "Status!", "providerPropertyType": "AdoptionStatus!", "consumerField": "Query.search(status:)", "providerField": "Query.search(status:)", "graph": "petstore_graph"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AGraphConsumerDeclaringAnEnumTheDeployedSubgraphRenamed_BreaksInItsOwnCheck() {
	this.assertNamedTypeGraphConsumerCheck("Status", "AdoptionStatus", `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0"},
		"operations": {"query": {"search": {"arguments": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "status", "consumerPropertyType": "Status!", "providerPropertyType": "AdoptionStatus!", "consumerField": "Query.search(status:)", "providerField": "Query.search(status:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphRenamingAnInputTheGraphConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeSubgraphCheck("SearchInput", "PetQuery", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"search": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "input", "consumerPropertyType": "SearchInput!", "providerPropertyType": "PetQuery!", "consumerField": "Query.search(input:)", "providerField": "Query.search(input:)", "graph": "petstore_graph"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AGraphConsumerDeclaringAnInputTheDeployedSubgraphRenamed_BreaksInItsOwnCheck() {
	this.assertNamedTypeGraphConsumerCheck("SearchInput", "PetQuery", `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0"},
		"operations": {"query": {"search": {"arguments": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "input", "consumerPropertyType": "SearchInput!", "providerPropertyType": "PetQuery!", "consumerField": "Query.search(input:)", "providerField": "Query.search(input:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_ASubgraphRenamingACustomScalarTheGraphConsumerDeclares_BreaksThatConsumer() {
	this.assertNamedTypeSubgraphCheck("DateTime", "Instant", `{"petstore_web": {
		"deployable": false,
		"participantVersion": "3.0.0",
		"operations": {"query": {"search": {"arguments": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "since", "consumerPropertyType": "DateTime!", "providerPropertyType": "Instant!", "consumerField": "Query.search(since:)", "providerField": "Query.search(since:)", "graph": "petstore_graph"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AGraphConsumerDeclaringACustomScalarTheDeployedSubgraphRenamed_BreaksInItsOwnCheck() {
	this.assertNamedTypeGraphConsumerCheck("DateTime", "Instant", `{"petstore_graph": {
		"deployable": false,
		"members": {"petstore_api": "1.4.0"},
		"operations": {"query": {"search": {"arguments": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_graph", "property": "$", "argument": "since", "consumerPropertyType": "DateTime!", "providerPropertyType": "Instant!", "consumerField": "Query.search(since:)", "providerField": "Query.search(since:)"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AProviderRenamingAnInterfaceTheConsumerReadsByItsName_BreaksThatConsumer() {
	this.deployNamedTypeProviderAndWeb(namedTypeWebContract)

	candidate := strings.NewReplacer("interface Node", "interface Entity", "implements Node", "implements Entity", "): Node\n", "): Entity\n").Replace(namedTypeAPISDL)

	this.assertNamedTypeCheck("petstore_api", "1.1.0", []contractFragment{{"schema.graphqls", candidate}}, false, `{"petstore_web": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"node": {"returns": [
			{"reason": "property_type_mismatch", "role": "provider", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "consumerPropertyType": "Node", "providerPropertyType": "Entity", "consumerField": "Query.node", "providerField": "Query.node"}}
		]}}}
	}}`)
}

func (this *IntegrationSuite) TestCanIDeployAndValidate_AConsumerSendingADeclaredScalarToAListArgument_BreaksInItsOwnCheck() {
	this.deployNamedTypeProviderAndWeb(namedTypeNamelessWebContract)

	contract := `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pets: {arguments: PetsArgs, returns: Pets}
schemas:
  PetsArgs: {type: object, properties: {ids: {type: scalar, name: ID}}}
  Pets: {type: array, items: {type: object, properties: {id: {type: string}}}}
`

	this.assertNamedTypeCheck("petstore_web", "1.1.0", []contractFragment{{"web.yaml", contract}}, false, `{"petstore_api": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"pets": {"arguments": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$", "argument": "ids", "consumerPropertyType": "ID!", "providerPropertyType": "[ID!]!", "consumerField": "Query.pets(ids:)", "providerField": "Query.pets(ids:)"}}
		]}}}
	}}`)
}
