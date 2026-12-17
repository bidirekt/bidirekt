package graphql_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/mapper/declarationmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

const satisfiabilityLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@interfaceObject"])
`

var satisfiabilityGraph = protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
	"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
}}

func satisfiabilityMember(t *testing.T, name, version, sdl string) *model.PersistedContract {
	t.Helper()

	declarations, _, readErr := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: name + ".graphqls", Content: satisfiabilityLink + sdl}}, satisfiabilityGraph)
	require.NoError(t, readErr)

	catalogued := protocol.Declarations{Resources: declarations.Resources}
	for _, schema := range declarations.Schemas {
		catalogued.AddSchema(schema)
	}

	extension, violations := graphqlcontracts.New().MergeExtensions(declarations.ExtensionPieces["graphql"])
	require.Empty(t, violations)

	return &model.PersistedContract{
		ParticipantName: name,
		Version:         version,
		Schemas:         declarationmapper.ToSchemaModels(catalogued),
		Extensions:      map[string]any{"graphql": extension},
	}
}

func satisfiabilityLeftOut(t *testing.T, subgraphs ...*model.PersistedContract) []graphqlcontracts.LeftOut {
	t.Helper()

	_, leftOut, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)
	require.Empty(t, errors)

	return leftOut
}

const satisfiabilityAPISDL = `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
}
`

const satisfiabilityReviewsSDL = `
type Pet @key(fields: "id"%s) {
  id: ID!
  reviews: [Review!]!
}

type Review {
  body: String!
}
`

func TestToComposedGraph_AFieldReachedThroughAResolvableKey_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", satisfiabilityAPISDL),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityReviewsSDL, "")),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AFieldBehindAKeyThatIsNotResolvable_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", satisfiabilityAPISDL),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityReviewsSDL, ", resolvable: false")),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.reviews", Cause: "query pet.reviews can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
	}, leftOut)
}

func TestToComposedGraph_AFieldNoKeyLeadsToFromOneRootField_LeavesOnlyThatRootFieldsCatalog(t *testing.T) {
	composed, leftOut, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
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
`),
	})
	require.Empty(t, errors)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.reviews", Coordinate: "Pet.name", Cause: "query reviews.pet.name can't be resolved: no resolvable @key leads from petstore_reviews 2.0.0 to petstore_api 1.4.0 on Pet"},
	}, leftOut)

	reviews := satisfiabilityReturnsCatalog(t, composed, "reviews")
	assert.NotContains(t, reviews["Pet"], "name")
	assert.Contains(t, reviews["Pet"], "id")
	assert.Contains(t, satisfiabilityReturnsCatalog(t, composed, "pet")["Pet"], "name")
}

func TestToComposedGraph_AFieldServedAtOneReachOfItsTypeUnderARootField_StaysInThatRootFieldsCatalog(t *testing.T) {
	composed, leftOut, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  name: String!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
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
`),
	})
	require.Empty(t, errors)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.reviews", Coordinate: "Pet.name", Cause: "query reviews.pet.name can't be resolved: no resolvable @key leads from petstore_reviews 2.0.0 to petstore_api 1.4.0 on Pet"},
	}, leftOut)

	assert.NotContains(t, satisfiabilityReturnsCatalog(t, composed, "reviews")["Pet"], "name")
	assert.Contains(t, satisfiabilityReturnsCatalog(t, composed, "pet")["Pet"], "name")
}

func satisfiabilityReturnsCatalog(t *testing.T, composed *model.PersistedContract, field string) model.Schemas {
	t.Helper()

	for _, resource := range composed.Resources {
		identity := resource.Identity.(graphqlmodel.Identity)
		if identity.Field == field && identity.Interaction == graphqlmodel.ReturnsInteraction {
			return resource.Schemas["graphql"]
		}
	}

	require.Failf(t, "no returns resource", "for %s", field)

	return nil
}

const compositeKeyReviewsSDL = `
type Pet @key(fields: "name owner { id }") {
  name: String!
  owner: Owner!
  reviews: [Review!]!
}

type Owner {
  id: ID!
}

type Review {
  body: String!
}
`

func TestToComposedGraph_AFieldReachedThroughACompositeKey_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "name owner { id }") {
  name: String!
  owner: Owner!
}

type Owner {
  id: ID!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", compositeKeyReviewsSDL),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_ACompositeKeyAFieldOfIsNotResolvedWhereTheQueryIs_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "name") {
  name: String!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", compositeKeyReviewsSDL),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.owner", Cause: "query pet.owner can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
		{RootField: "Query.pet", Coordinate: "Pet.reviews", Cause: "query pet.reviews can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
	}, leftOut)
}

func TestToComposedGraph_AFieldOnlyAnotherSubgraphResolvesOnATypeWithoutAKey_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  latestReview: Review
}

type Review @shareable {
  id: ID!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Review @shareable {
  id: ID!
  body: String!
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Review.body", Cause: "query pet.latestReview.body can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Review"},
	}, leftOut)
}

func TestToComposedGraph_ARecursiveType_IsWalkedOnce(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  parent: Pet
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityReviewsSDL, "")),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AQueryFromARootTheSchemaNamesOtherwise_IsWalkedLikeAnyQuery(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", "schema {\n  query: RootQuery\n}\n\ntype RootQuery {\n  pet(id: ID!): Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n  name: String!\n}\n"),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityReviewsSDL, ", resolvable: false")),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.reviews", Cause: "query pet.reviews can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
	}, leftOut)
}

func TestToComposedGraph_ATypeNoQueryReaches_IsNotChecked(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", satisfiabilityAPISDL+`
type Owner @key(fields: "id") {
  id: ID!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Owner @key(fields: "id", resolvable: false) {
  id: ID!
  email: String!
}
`),
	)

	assert.Empty(t, leftOut)
}

const providesLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@external", "@provides"])
`

func TestToComposedGraph_AnExternalFieldReachedThroughAProvides_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", providesLink+`
type Query {
  reviews: [Review!]!
}

type Review {
  id: ID!
  author: Owner @provides(fields: "name")
}

type Owner @key(fields: "id") {
  id: ID!
  name: String @external
}
`),
		satisfiabilityMember(t, "petstore_owners", "1.4.0", `
type Owner @key(fields: "id", resolvable: false) {
  id: ID!
  name: String @shareable
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AnExternalFieldReachedWithoutTheProvides_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", providesLink+`
type Query {
  reviews: [Review!]!
  owner: Owner
}

type Review {
  id: ID!
  author: Owner @provides(fields: "name")
}

type Owner @key(fields: "id") {
  id: ID!
  name: String @external
}
`),
		satisfiabilityMember(t, "petstore_owners", "1.4.0", `
type Owner @key(fields: "id", resolvable: false) {
  id: ID!
  name: String @shareable
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.owner", Coordinate: "Owner.name", Cause: "query owner.name can't be resolved: no resolvable @key leads from petstore_reviews 2.0.0 to petstore_owners 1.4.0 on Owner"},
	}, leftOut)
}

func TestToComposedGraph_ATypeExternalExtensionReachedThroughAProvides_LeavesOnlyTheKeyFieldUnresolved(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", providesLink+`
type Query {
  reviews: [Review!]!
}

type Review {
  id: ID!
  author: Owner @provides(fields: "name email")
}

type Owner @key(fields: "id") {
  id: ID!
}

extend type Owner @external {
  name: String
  email: String
}
`),
		satisfiabilityMember(t, "petstore_owners", "1.4.0", `
type Owner @key(fields: "id") {
  id: ID!
  name: String @shareable
  email: String @shareable
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.reviews", Coordinate: "Owner.id", Cause: "query reviews.author.id can't be resolved: no resolvable @key leads from petstore_reviews 2.0.0 to petstore_owners 1.4.0 on Owner"},
	}, leftOut)
}

func TestToComposedGraph_AFieldANestedProvidesSelects_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", providesLink+`
type Query {
  reviews: [Review!]!
}

type Review {
  id: ID!
  author: Owner @provides(fields: "address { city }")
}

type Owner @key(fields: "id") {
  id: ID!
  address: Address @external
}

type Address {
  city: String @external
}
`),
		satisfiabilityMember(t, "petstore_owners", "1.4.0", `
type Owner @key(fields: "id", resolvable: false) {
  id: ID!
  address: Address @shareable
}

type Address {
  city: String @shareable
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AFieldAProvidesSelectsThroughAnInlineFragment_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", providesLink+`
type Query {
  items: [Item!]! @provides(fields: "... on Book { title }")
}

interface Item {
  id: ID!
}

type Book implements Item @key(fields: "id") {
  id: ID!
  title: String @external
}
`),
		satisfiabilityMember(t, "petstore_catalog", "1.4.0", `
interface Item {
  id: ID!
}

type Book implements Item @key(fields: "id", resolvable: false) {
  id: ID!
  title: String @shareable
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AKeyAProvidesSelects_LeadsToTheSubgraphThatResolvesTheRest(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", providesLink+`
type Query {
  reviews: [Review!]!
}

type Review {
  id: ID!
  author: Owner @provides(fields: "id")
}

type Owner @key(fields: "id") {
  id: ID! @external
}
`),
		satisfiabilityMember(t, "petstore_owners", "1.4.0", `
type Owner @key(fields: "id") {
  id: ID!
  name: String
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AFieldTheProvidesOfARootFieldSelects_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", providesLink+`
type Query {
  me: Owner @provides(fields: "name")
}

type Owner @key(fields: "id") {
  id: ID!
  name: String @external
}
`),
		satisfiabilityMember(t, "petstore_owners", "1.4.0", `
type Owner @key(fields: "id", resolvable: false) {
  id: ID!
  name: String @shareable
}
`),
	)

	assert.Empty(t, leftOut)
}

const satisfiabilityUnionHolderSDL = `
type Query {
  %s: Holder @shareable
}

type Holder @shareable {
  item: Result
}

union Result = Book

type Book @shareable {
  id: ID!
}
`

const satisfiabilityBookHolderSDL = `
type Query {
  %s: Holder @shareable
}

type Holder @shareable {
  item: Book
}

type Book @shareable {
  id: ID!
  title: String
}
`

func TestToComposedGraph_AFieldOfTheMemberASubgraphReturnsForTheUnion_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", fmt.Sprintf(satisfiabilityUnionHolderSDL, "holder")),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityBookHolderSDL, "holder")),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AFieldOfTheMemberReachedOnlyFromTheSubgraphReturningTheUnion_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", fmt.Sprintf(satisfiabilityUnionHolderSDL, "api")),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityBookHolderSDL, "reviews")),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.api", Coordinate: "Book.title", Cause: "query api.item.title can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Book"},
	}, leftOut)
}

func TestToComposedGraph_AFieldOfAMemberASubgraphAtTheUnionNeverReturns_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  holder: Holder @shareable
}

type Holder @shareable {
  item: Result
}

union Result = Book | Movie

type Book @shareable {
  id: ID!
}

type Movie @shareable {
  name: String
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Query {
  holder: Holder @shareable
}

type Holder @shareable {
  item: Book
}

type Book @shareable {
  id: ID!
}

type Movie @shareable {
  name: String
  year: Int
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_ASharedUnionWhoseSubgraphsReturnNoMemberInCommon_ComposesWithEveryMember(t *testing.T) {
	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  result: Result @shareable
}

union Result = Book

type Book @shareable {
  id: ID!
  title: String
}

type Movie @shareable {
  name: String
  year: Int
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Query {
  result: Result @shareable
}

union Result = Movie

type Book @shareable {
  id: ID!
  pages: Int
}

type Movie @shareable {
  name: String
}
`),
	})
	require.Empty(t, errors)

	assert.Equal(t, model.Schema{"": {Type: "union"}, "(Book)": {Ref: "Book"}, "(Movie)": {Ref: "Movie"}}, composed.Schemas["graphql"]["Result"])
}

func TestToComposedGraph_FieldsOfMembersOnlyOneSubgraphAtASharedUnionReturns_Compose(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  result: Result @shareable
}

union Result = Book | Movie

type Book @shareable {
  title: String
}

type Movie @shareable {
  name: String
}

type Song @shareable {
  length: Int
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Query {
  result: Result @shareable
}

union Result = Movie | Song

type Book @shareable {
  pages: Int
}

type Movie @shareable {
  name: String
  year: Int
}

type Song @shareable {
  title: String
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AFieldOfAnImplementationASubgraphMarkingTheInterfaceObjectNeverReturns_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  media: Media @shareable
}

interface Media @key(fields: "id") {
  id: ID!
}

type Book implements Media @key(fields: "id") {
  id: ID!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Query {
  media: Media @shareable
}

type Media @key(fields: "id") @interfaceObject {
  id: ID!
  reviews: [String!]!
}
`),
		satisfiabilityMember(t, "petstore_catalog", "3.0.0", `
type Book @key(fields: "id", resolvable: false) {
  id: ID!
  pages: Int
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.media", Coordinate: "Book.pages", Cause: "query media.pages can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_catalog 3.0.0 on Book"},
	}, leftOut)
}

func TestToComposedGraph_AFieldOfTheImplementationASubgraphReturnsForTheInterface_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  holder: Holder @shareable
}

type Holder @shareable {
  item: Node
}

interface Node {
  id: ID!
}

type Thing implements Node @shareable {
  id: ID!
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Query {
  holder: Holder @shareable
}

type Holder @shareable {
  item: Thing
}

type Thing @shareable {
  id: ID!
  rating: Int
}
`),
	)

	assert.Empty(t, leftOut)
}

const satisfiabilityNodeHolderSDL = `
type Query {
  %s: Holder @shareable
}

type Holder @shareable {
  item: Node
}

interface Node {
  id: ID!
}

type Dog implements Node @shareable {
  id: ID!
}
`

const satisfiabilityAnimalHolderSDL = `
type Query {
  %s: Holder @shareable
}

type Holder @shareable {
  item: Animal
}

interface Node {
  id: ID!
}

interface Animal implements Node {
  id: ID!
  name: String
}

type Dog implements Animal & Node @shareable {
  id: ID!
  name: String
  color: String
}
`

func TestToComposedGraph_FieldsOfAnImplementationASubgraphReturnsForAnInterfaceThatImplementsTheOther_Compose(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", fmt.Sprintf(satisfiabilityNodeHolderSDL, "holder")),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityAnimalHolderSDL, "holder")),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_FieldsOfAnImplementationReachedOnlyFromTheSubgraphReturningTheWiderInterface_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", fmt.Sprintf(satisfiabilityNodeHolderSDL, "api")),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(satisfiabilityAnimalHolderSDL, "reviews")),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.api", Coordinate: "Animal.name", Cause: "query api.item.name can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Dog"},
		{RootField: "Query.api", Coordinate: "Dog.color", Cause: "query api.item.color can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Dog"},
		{RootField: "Query.api", Coordinate: "Dog.name", Cause: "query api.item.name can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Dog"},
	}, leftOut)
}

func TestToComposedGraph_AQueryRootAPayloadReturns_EntersEverySubgraphThatDefinesIt(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  status: String
}

type Mutation {
  addPet(name: String!): AddPetPayload
}

type AddPetPayload {
  query: Query
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Query {
  reviews: [Review!]!
}

type Review {
  body: String!
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_AMutationRootAMutationReturns_EntersEverySubgraphThatDefinesIt(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  status: String
}

type Mutation {
  chain: Mutation
}
`),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Query {
  reviews: [Review!]!
}

type Mutation {
  addReview(body: String!): Review
}

type Review {
  body: String!
}
`),
	)

	assert.Empty(t, leftOut)
}

const nestedKeyAPISDL = `
type Query {
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  owner: Owner @shareable%s
}

type Owner @key(fields: "id") {
  id: ID!
  email: String @external
}
`

const nestedKeyReviewsSDL = `
type Pet @key(fields: "owner { email }") {
  owner: Owner @shareable
  reviews: [Review!]!
}

type Owner @key(fields: "id") {
  id: ID!
  email: String @shareable
}

type Review {
  body: String!
}
`

func TestToComposedGraph_ANestedKeyFieldTheProvidesOfItsParentFieldSelects_LeadsToTheSubgraphThatResolvesTheRest(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", providesLink+fmt.Sprintf(nestedKeyAPISDL, ` @provides(fields: "email")`)),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", nestedKeyReviewsSDL),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_ANestedKeyFieldThatIsExternalWithoutAProvides_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", providesLink+fmt.Sprintf(nestedKeyAPISDL, "")),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", nestedKeyReviewsSDL),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.reviews", Cause: "query pet.reviews can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
	}, leftOut)
}

const requiresLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@external", "@requires"])
`

func TestToComposedGraph_ARequiresWhatAKeyLeadsTo_Composes(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_shipping", "2.0.0", requiresLink+`
type Query {
  pet: Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  weight: Int @external
  shippingCost: Int @requires(fields: "weight")
}
`),
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Pet @key(fields: "id") {
  id: ID!
  weight: Int
}
`),
	)

	assert.Empty(t, leftOut)
}

func TestToComposedGraph_ARequiresOfAFieldNoKeyLeadsTo_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_shipping", "2.0.0", requiresLink+`
type Pet @key(fields: "id") {
  id: ID!
  dimensions: Dimensions @external
  shippingCost: Int @requires(fields: "dimensions { weight }")
}

type Dimensions {
  weight: Int @external
}
`),
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet: Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  dimensions: Dimensions
}

type Dimensions {
  weight: Int
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.shippingCost", Cause: `query pet.shippingCost can't be resolved: no resolvable @key leads from petstore_shipping 2.0.0 to what its @requires(fields: "dimensions { weight }") selects on Pet`},
	}, leftOut)
}

const requiresInaccessibleLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@external", "@requires", "@inaccessible"])
`

func TestToComposedGraph_ARequiresThroughAFieldThatLeftTheGraph_ComposesWithTheRequiringField(t *testing.T) {
	cases := map[string]struct{ dimensions, weight string }{
		"its type @inaccessible":      {dimensions: " @inaccessible", weight: ""},
		"its type left with no field": {dimensions: "", weight: " @inaccessible"},
	}

	for title, tc := range cases {
		t.Run(title, func(t *testing.T) {
			composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
				satisfiabilityMember(t, "petstore_shipping", "2.0.0", requiresInaccessibleLink+`
type Pet @key(fields: "id") {
  id: ID!
  dimensions: Dimensions @external
  shippingCost: Int @requires(fields: "dimensions { weight }")
}

type Dimensions`+tc.dimensions+` {
  weight: Int @external`+tc.weight+`
}
`),
				satisfiabilityMember(t, "petstore_api", "1.4.0", requiresInaccessibleLink+`
type Query {
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  dimensions: Dimensions
}

type Dimensions`+tc.dimensions+` {
  weight: Int`+tc.weight+`
}
`),
			})
			require.Empty(t, errors)

			assert.Equal(t, model.Schema{"": {Type: "object"}, "id": {Type: "string", Scalar: "ID"}, "shippingCost": {Type: "integer", Nullable: true}}, composed.Schemas["graphql"]["Pet"])
		})
	}
}

const labelledOverrideLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.8", import: ["@external", "@requires", "@override", "@fromContext"])
`

const labelledOverrideAPISDL = `
type Query {
  pet: Pet
}

type Pet @key(fields: "id", resolvable: false) {
  id: ID!
  weight: Int
  cost: Int
}
`

func TestToComposedGraph_ALabelledOverrideWhoseSideRequiresWhatNoKeyLeadsTo_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_shipping", "2.0.0", labelledOverrideLink+`
type Pet @key(fields: "id") {
  id: ID!
  weight: Int @external
  cost: Int @requires(fields: "weight") @override(from: "petstore_api", label: "percent(50)")
}
`),
		satisfiabilityMember(t, "petstore_api", "1.4.0", labelledOverrideAPISDL),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.cost", Cause: `query pet.cost can't be resolved: no resolvable @key leads from petstore_shipping 2.0.0 to what its @requires(fields: "weight") selects on Pet`},
	}, leftOut)
}

func TestToComposedGraph_ALabelledOverrideWhoseSideReadsAContextNoTypeAboveSets_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_shipping", "2.0.0", labelledOverrideLink+`
type Pet @key(fields: "id") {
  id: ID!
  cost(code: String @fromContext(field: "$owner { code }")): Int @override(from: "petstore_api", label: "percent(50)")
}
`),
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  cost: Int
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.cost", Cause: "query pet.cost can't be resolved: petstore_shipping 2.0.0 fills an argument of Pet.cost from the context owner, which no type above it in the query sets"},
	}, leftOut)
}

func TestToComposedGraph_AFieldBehindAKeyThatIsNotAFieldSet_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_api", "1.4.0", satisfiabilityAPISDL),
		satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Pet @key(fields: "id {") {
  id: ID!
  reviews: [Review!]!
}

type Review {
  body: String!
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.reviews", Cause: "query pet.reviews can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
	}, leftOut)
}

func TestToComposedGraph_AFieldBehindAKeyNamingAFieldItsSubgraphLacks_IsLeftOutOfItsRootField(t *testing.T) {
	for _, fields := range []string{"name", "owner { email }"} {
		leftOut := satisfiabilityLeftOut(t,
			satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
  owner: Owner!
}

type Owner {
  id: ID!
  email: String!
}
`),
			satisfiabilityMember(t, "petstore_reviews", "2.0.0", `
type Pet @key(fields: "`+fields+`") {
  id: ID!
  owner: Owner!
  reviews: [Review!]!
}

type Owner {
  id: ID!
}

type Review {
  body: String!
}
`),
		)

		assert.Equal(t, []graphqlcontracts.LeftOut{
			{RootField: "Query.pet", Coordinate: "Pet.reviews", Cause: "query pet.reviews can't be resolved: no resolvable @key leads from petstore_api 1.4.0 to petstore_reviews 2.0.0 on Pet"},
		}, leftOut, fields)
	}
}

func TestToComposedGraph_ARequiresThatIsNotAFieldSet_IsLeftOutOfItsRootField(t *testing.T) {
	leftOut := satisfiabilityLeftOut(t,
		satisfiabilityMember(t, "petstore_shipping", "2.0.0", requiresLink+`
type Query {
  pet: Pet
}

type Pet @key(fields: "id") {
  id: ID!
  weight: Int @external
  shippingCost: Int @requires(fields: "weight {")
}
`),
		satisfiabilityMember(t, "petstore_api", "1.4.0", `
type Pet @key(fields: "id") {
  id: ID!
  weight: Int
}
`),
	)

	assert.Equal(t, []graphqlcontracts.LeftOut{
		{RootField: "Query.pet", Coordinate: "Pet.shippingCost", Cause: `query pet.shippingCost can't be resolved: the @requires(fields: "weight {") of petstore_shipping 2.0.0 is not a valid field set`},
	}, leftOut)
}
