package graphql_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/mapper/declarationmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

const rulesLink = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable", "@inaccessible", "@external", "@override", "@interfaceObject"])
`

var rulesGraph = protocol.Declarations{ExtensionPieces: map[string][]protocol.ExtensionPiece{
	"graphql": {{Source: "graph.yaml", Value: graphqlmodel.Extension{Graph: "petstore_graph", GraphSource: "graph.yaml"}}},
}}

func rulesMember(t *testing.T, name, version, sdl string) *model.PersistedContract {
	t.Helper()

	declarations, _, readErr := graphqlcontracts.NewSDLFormat().ToDeclarations([]model.ContractFile{{Source: name + ".graphqls", Content: rulesLink + sdl}}, rulesGraph)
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

func rulesErrors(subgraphs ...*model.PersistedContract) []string {
	_, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)

	return errors
}

const rulesArgumentSDL = `
type Query {
  pet(id: ID!, debug: %s @inaccessible): Pet
}

type Pet {
  id: ID!
}
`

func TestToComposedGraph_ARequiredArgumentThatIsInaccessible_Fails(t *testing.T) {
	errors := rulesErrors(rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesArgumentSDL, "Boolean!")))

	assert.Equal(t, []string{"petstore_api 1.4.0 requires Query.pet(debug:), which is @inaccessible"}, errors)
}

func TestToComposedGraph_AnOptionalArgumentThatIsInaccessible_Composes(t *testing.T) {
	assert.Empty(t, rulesErrors(rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesArgumentSDL, "Boolean"))))
}

const rulesInputFieldSDL = `
type Query {
  pets(filter: PetFilter): [Pet!]!
}

input PetFilter {
  name: String
  secret: %s @inaccessible
}

type Pet {
  id: ID!
}
`

func TestToComposedGraph_ARequiredInputFieldThatIsInaccessible_Fails(t *testing.T) {
	errors := rulesErrors(rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesInputFieldSDL, "String!")))

	assert.Equal(t, []string{"petstore_api 1.4.0 requires PetFilter.secret, which is @inaccessible"}, errors)
}

func TestToComposedGraph_AnOptionalInputFieldThatIsInaccessible_Composes(t *testing.T) {
	assert.Empty(t, rulesErrors(rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesInputFieldSDL, "String"))))
}

func rulesComposed(t *testing.T, subgraphs ...*model.PersistedContract) *model.PersistedContract {
	t.Helper()

	composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", subgraphs)
	require.Empty(t, errors)

	return composed
}

func rulesRootFields(composed *model.PersistedContract) []string {
	var fields []string
	for _, resource := range composed.Resources {
		if identity := resource.Identity.(graphqlmodel.Identity); identity.Interaction == graphqlmodel.ReturnsInteraction {
			fields = append(fields, identity.Field)
		}
	}

	slices.Sort(fields)

	return fields
}

var rulesEmptyArguments = model.Schema{"": {Type: "object"}}

const rulesReferenceSDL = `
type Query {
  pet: Pet
  pets(filter: PetFilter%s): [Pet!]!
}

type Pet {
  id: ID!
  audit: Audit%s
}

type Audit @inaccessible {
  entries: Int
}

input PetFilter %s {
  name: String
}
`

func TestToComposedGraph_AFieldOrOptionalArgumentWhoseTypeIsInaccessible_LeavesTheGraph(t *testing.T) {
	composed := rulesComposed(t, rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesReferenceSDL, "", "", "@inaccessible")))

	schemas := composed.Schemas["graphql"]
	assert.Equal(t, model.Schema{"": {Type: "object"}, "id": {Type: "string", Scalar: "ID"}}, schemas["Pet"])
	assert.Empty(t, schemas["Query"]["pets"].Arguments)
	assert.Equal(t, rulesEmptyArguments, schemas["Query:pets:arguments"])
	assert.Equal(t, []string{"pet", "pets"}, rulesRootFields(composed))
}

func TestToComposedGraph_ARequiredArgumentWhoseTypeIsInaccessible_Fails(t *testing.T) {
	errors := rulesErrors(rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesReferenceSDL, "!", " @inaccessible", "@inaccessible")))

	assert.Equal(t, []string{"petstore_api 1.4.0 requires Query.pets(filter:), whose type PetFilter is @inaccessible"}, errors)
}

func TestToComposedGraph_AnInaccessibleTypeOnlyInaccessibleElementsUse_Composes(t *testing.T) {
	assert.Empty(t, rulesErrors(rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesReferenceSDL, "", " @inaccessible", ""))))
}

const rulesEmptiedSDL = `
type Query {
  pet: Pet
  owner: Owner
  search: Search
}

type Pet {
  audit: Audit
}

type Audit {
  entries: Int @inaccessible
}

type Owner {
  id: ID!
}

union Search = Pet | Owner
`

func TestToComposedGraph_AnObjectLeftWithNoField_LeavesTheGraphWithEveryFieldOfItsTypeInTurn(t *testing.T) {
	composed := rulesComposed(t, rulesMember(t, "petstore_api", "1.4.0", rulesEmptiedSDL))

	schemas := composed.Schemas["graphql"]
	assert.NotContains(t, schemas, "Audit")
	assert.NotContains(t, schemas, "Pet")
	assert.Equal(t, model.Schema{"": {Type: "union"}, "(Owner)": {Ref: "Owner"}}, schemas["Search"])
	assert.Equal(t, []string{"owner", "search"}, rulesRootFields(composed))
}

func TestToComposedGraph_AUnionOrAnInterfaceLeftWithNoMember_LeavesTheGraphWithEveryFieldOfItsType(t *testing.T) {
	cases := map[string]string{
		"a union":      "union Search = Pet",
		"an interface": "interface Search {\n  id: ID\n}\n\nextend type Pet implements Search",
	}

	for title, search := range cases {
		t.Run(title, func(t *testing.T) {
			composed := rulesComposed(t, rulesMember(t, "petstore_api", "1.4.0", `
type Query {
  owner: Owner
  search: Search
}

type Pet {
  id: ID @inaccessible
}

type Owner {
  id: ID!
}

`+search+`
`))

			assert.NotContains(t, composed.Schemas["graphql"], "Search")
			assert.Equal(t, []string{"owner"}, rulesRootFields(composed))
		})
	}
}

func TestToComposedGraph_AnInterfaceNoSubgraphImplements_LeavesTheGraphWithEveryFieldOfItsType(t *testing.T) {
	composed := rulesComposed(t, rulesMember(t, "petstore_api", "1.4.0", `
type Query {
  node: Node
  pet: Pet
}

interface Node {
  id: ID!
}

type Pet {
  id: ID!
}
`))

	assert.NotContains(t, composed.Schemas["graphql"], "Node")
	assert.Equal(t, []string{"pet"}, rulesRootFields(composed))
}

const rulesInputFieldTypeSDL = `
type Query {
  pets(filter: PetFilter): [Pet!]!
}

type Pet {
  id: ID!
}

input PetFilter {
  name: String
  owner: OwnerFilter%s
}

input OwnerFilter @inaccessible {
  name: String
}
`

func TestToComposedGraph_AnOptionalInputFieldWhoseTypeIsInaccessible_LeavesTheGraph(t *testing.T) {
	composed := rulesComposed(t, rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesInputFieldTypeSDL, "")))

	assert.Equal(t, model.Schema{"": {Type: "object"}, "name": {Type: "string", Nullable: true, Optional: true}}, composed.Schemas["graphql"]["PetFilter"])
}

func TestToComposedGraph_ARequiredInputFieldWhoseTypeIsInaccessible_Fails(t *testing.T) {
	errors := rulesErrors(rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesInputFieldTypeSDL, "!")))

	assert.Equal(t, []string{"petstore_api 1.4.0 requires PetFilter.owner, whose type OwnerFilter is @inaccessible"}, errors)
}

func TestToComposedGraph_AnArgumentRequiredOnlyWhereTheFieldIsOverridden_LeavesTheGraph(t *testing.T) {
	composed := rulesComposed(t,
		rulesMember(t, "petstore_api", "1.4.0", "type Query {\n  pet: Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n  name(filter: Secret!): String\n}\n\ninput Secret @inaccessible {\n  code: String\n}\n"),
		rulesMember(t, "petstore_reviews", "2.0.0", "type Pet @key(fields: \"id\") {\n  id: ID!\n  name(filter: Secret): String @override(from: \"petstore_api\")\n}\n\ninput Secret @inaccessible {\n  code: String\n}\n"),
	)

	schemas := composed.Schemas["graphql"]
	require.Contains(t, schemas["Pet"], "name")
	assert.Empty(t, schemas["Pet"]["name"].Arguments)
	assert.NotContains(t, schemas, "Pet:name:arguments")
}

func TestToComposedGraph_AnArgumentLeavingAnInterfaceObjectField_LeavesEveryImplementationWithoutIt(t *testing.T) {
	composed := rulesComposed(t,
		rulesMember(t, "petstore_api", "1.4.0", "type Query {\n  media: [Media!]!\n}\n\ninterface Media @key(fields: \"id\") {\n  id: ID!\n}\n\ntype Book implements Media @key(fields: \"id\") {\n  id: ID!\n}\n"),
		rulesMember(t, "petstore_reviews", "2.0.0", "type Media @key(fields: \"id\") @interfaceObject {\n  id: ID!\n  reviews(filter: Secret): [String!]!\n}\n\ninput Secret @inaccessible {\n  code: String\n}\n"),
	)

	schemas := composed.Schemas["graphql"]
	require.Contains(t, schemas["Book"], "reviews")
	assert.Empty(t, schemas["Media"]["reviews"].Arguments)
	assert.Empty(t, schemas["Book"]["reviews"].Arguments)
	assert.NotContains(t, schemas, "Media:reviews:arguments")
}

func TestToComposedGraph_AnInputWhoseFieldTheSubgraphsTypeApart_FailsOnlyOnThatField(t *testing.T) {
	errors := rulesErrors(
		rulesMember(t, "petstore_api", "1.4.0", "type Query {\n  pets(filter: PetFilter!): Int\n}\n\ninput PetFilter {\n  name: String\n}\n"),
		rulesMember(t, "petstore_reviews", "2.0.0", "type Query {\n  pets(filter: PetFilter!): Int\n}\n\ninput PetFilter {\n  name: Int\n}\n"),
	)

	assert.Equal(t, []string{"petstore_api 1.4.0 and petstore_reviews 2.0.0 disagree on PetFilter.name: String in petstore_api, Int in petstore_reviews"}, errors)
}

func TestToComposedGraph_AnInputTheSubgraphsShareNoFieldOf_LeavesTheGraphWithTheArgument(t *testing.T) {
	composed := rulesComposed(t,
		rulesMember(t, "petstore_api", "1.4.0", "type Query {\n  pets(filter: PetFilter): Int @shareable\n}\n\ninput PetFilter {\n  name: String\n}\n"),
		rulesMember(t, "petstore_reviews", "2.0.0", "type Query {\n  pets(filter: PetFilter): Int @shareable\n}\n\ninput PetFilter {\n  rating: Int\n}\n"),
	)

	schemas := composed.Schemas["graphql"]
	assert.NotContains(t, schemas, "PetFilter")
	assert.Equal(t, rulesEmptyArguments, schemas["Query:pets:arguments"])
	assert.Equal(t, []string{"pets"}, rulesRootFields(composed))
}

func TestToComposedGraph_ARequiredArgumentWhoseInputHasNoFieldLeft_Fails(t *testing.T) {
	errors := rulesErrors(rulesMember(t, "petstore_api", "1.4.0", "type Query {\n  pets(filter: PetFilter!): Int\n}\n\ninput PetFilter {\n  name: String @inaccessible\n}\n"))

	assert.Equal(t, []string{"petstore_api 1.4.0 requires Query.pets(filter:), whose type PetFilter has nothing left in the graph"}, errors)
}

const rulesEnumSDL = `
type Query {
  pets(size: Size): Int @shareable
}

enum Size {
  %s
}
`

func TestToComposedGraph_AnInputEnumTheSubgraphsShareNoValueOf_LeavesTheGraphWithTheArgument(t *testing.T) {
	composed := rulesComposed(t,
		rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesEnumSDL, "SMALL")),
		rulesMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(rulesEnumSDL, "LARGE")),
	)

	schemas := composed.Schemas["graphql"]
	assert.NotContains(t, schemas, "Size")
	assert.Equal(t, rulesEmptyArguments, schemas["Query:pets:arguments"])
}

func TestToComposedGraph_AnInputEnumTheSubgraphsShareAValueOf_Composes(t *testing.T) {
	assert.Empty(t, rulesErrors(
		rulesMember(t, "petstore_api", "1.4.0", fmt.Sprintf(rulesEnumSDL, "SMALL\n  LARGE")),
		rulesMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(rulesEnumSDL, "LARGE")),
	))
}

const rulesExternalSDL = `
type Pet @key(fields: "id") {
  id: ID!
  weight: Int @external%s
}
`

func TestToComposedGraph_AFieldOnlyExternalWhereverItIsDeclared_LeavesTheGraph(t *testing.T) {
	for _, inaccessible := range []string{"", " @inaccessible"} {
		composed, _, errors := graphqlcontracts.ToComposedGraph("petstore_graph", []*model.PersistedContract{
			rulesMember(t, "petstore_api", "1.4.0", "type Query {\n  pet: Pet\n}\n\ntype Pet @key(fields: \"id\") {\n  id: ID!\n}\n"),
			rulesMember(t, "petstore_reviews", "2.0.0", fmt.Sprintf(rulesExternalSDL, inaccessible)),
		})
		require.Empty(t, errors, inaccessible)

		assert.Equal(t, model.Schema{"": {Type: "object"}, "id": {Type: "string", Scalar: "ID"}}, composed.Schemas["graphql"]["Pet"], inaccessible)
	}
}
