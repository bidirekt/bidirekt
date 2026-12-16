package graphql_test

import (
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/contractfiles"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

const rulesSchemas = `
Pet:
  type: object
  properties:
    bornAt: {type: scalar, name: DateTime}
    owner: {ref: Owner, nullable: true}
    reviews:
      type: array
      items: {ref: Review}
      arguments: ReviewsArgs
Owner:
  type: object
  properties:
    since: {type: scalar, name: Date}
Review:
  type: object
  properties:
    stars: {type: integer}
ReviewsArgs:
  type: object
  properties:
    first: {type: scalar, name: Count}
Unreached:
  type: object
  properties:
    at: {type: scalar, name: DateTime}
`

func rulesDeclarations(t *testing.T, resources ...protocol.ResourceDeclaration) protocol.Declarations {
	t.Helper()

	var schemas map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(rulesSchemas), &schemas))

	declarations := protocol.Declarations{Resources: resources, Catalog: map[string]contract.SchemasMap{model.YAMLNamespace: {}}}
	for _, name := range contract.Document(schemas).Keys() {
		schema := contract.SchemaFromDocument(contract.Document(schemas).Mapping(name))
		declarations.Schemas = append(declarations.Schemas, protocol.SchemaDeclaration{Source: "schemas.yaml", Namespace: model.YAMLNamespace, Name: name, Schema: schema})
		declarations.Catalog[model.YAMLNamespace][name] = schema
	}

	return declarations
}

func rulesResource(resourceProtocol model.Protocol, schemaName string) protocol.ResourceDeclaration {
	return protocol.ResourceDeclaration{
		Source:     "web.yaml",
		Namespace:  model.YAMLNamespace,
		SchemaName: schemaName,
		Resource:   model.UploadedResource{Resource: model.Resource{Direction: model.Consumes, Protocol: resourceProtocol, Body: model.Output}},
	}
}

func rulesViolations(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation
	for _, rule := range graphqlcontracts.New().Rules() {
		violations = append(violations, rule(declarations)...)
	}

	return violation.SortedByLocation(violations)
}

func TestRules_ScalarsAndArgumentsAnotherProtocolReaches_AreRefusedWhereWritten(t *testing.T) {
	declarations := rulesDeclarations(t,
		rulesResource("rest", "Pet"),
		rulesResource("rest", "Owner"),
	)

	assert.Equal(t, []violation.Violation{
		{ErrorCode: "schema.scalar_not_allowed", Path: "schemas;Owner;properties;since;type", Source: "schemas.yaml", Details: map[string]any{"protocol": "rest"}},
		{ErrorCode: "schema.scalar_not_allowed", Path: "schemas;Pet;properties;bornAt;type", Source: "schemas.yaml", Details: map[string]any{"protocol": "rest"}},
		{ErrorCode: "schema.arguments_not_allowed", Path: "schemas;Pet;properties;reviews;arguments", Source: "schemas.yaml", Details: map[string]any{"protocol": "rest"}},
	}, rulesViolations(declarations))
}

func TestRules_SchemasOnlyGraphQLReaches_AreAllowed(t *testing.T) {
	declarations := rulesDeclarations(t, rulesResource(graphqlmodel.Protocol, "Pet"))

	assert.Empty(t, rulesViolations(declarations))
}

func TestRules_AResourceWithoutSchema_ReachesNothing(t *testing.T) {
	undescribed := rulesResource("rest", "")
	undescribed.WithoutSchema = true

	assert.Empty(t, rulesViolations(rulesDeclarations(t, undescribed)))
}

func TestRules_AScalarAtTheTopOfASchema_IsRefusedAtItsType(t *testing.T) {
	declarations := protocol.Declarations{
		Resources: []protocol.ResourceDeclaration{rulesResource("rest", "BornAt")},
		Schemas:   []protocol.SchemaDeclaration{{Source: "api.yaml", Namespace: model.YAMLNamespace, Name: "BornAt", Schema: contract.Schema{Type: model.ScalarType, Scalar: "DateTime"}}},
		Catalog:   map[string]contract.SchemasMap{model.YAMLNamespace: {"BornAt": {Type: model.ScalarType, Scalar: "DateTime"}}},
	}

	assert.Equal(t, []violation.Violation{
		{ErrorCode: "schema.scalar_not_allowed", Path: "schemas;BornAt;type", Source: "api.yaml", Details: map[string]any{"protocol": "rest"}},
	}, rulesViolations(declarations))
}

func unionWithPropertiesDeclarations(resourceProtocol model.Protocol) protocol.Declarations {
	node := contract.Schema{
		Type:         model.UnionType,
		Properties:   map[string]contract.Schema{"id": {Type: model.StringType}},
		UnionMembers: map[string]contract.Schema{"User": {Ref: "UserName"}},
	}
	userName := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"name": {Type: model.StringType}}}
	search := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"node": node}}

	return protocol.Declarations{
		Resources: []protocol.ResourceDeclaration{rulesResource(resourceProtocol, "Node"), rulesResource(resourceProtocol, "Search")},
		Schemas: []protocol.SchemaDeclaration{
			{Source: "web.yaml", Namespace: model.YAMLNamespace, Name: "Node", Schema: node},
			{Source: "web.yaml", Namespace: model.YAMLNamespace, Name: "Search", Schema: search},
			{Source: "web.yaml", Namespace: model.YAMLNamespace, Name: "UserName", Schema: userName},
		},
		Catalog: map[string]contract.SchemasMap{model.YAMLNamespace: {"Node": node, "Search": search, "UserName": userName}},
	}
}

func TestRules_AUnionWithPropertiesAnotherProtocolReaches_IsAllowed(t *testing.T) {
	assert.Empty(t, rulesViolations(unionWithPropertiesDeclarations("rest")))
}

func TestRules_AUnionWithPropertiesOnlyGraphQLReaches_IsAllowed(t *testing.T) {
	assert.Empty(t, rulesViolations(unionWithPropertiesDeclarations(graphqlmodel.Protocol)))
}

func inlineMemberAndAnyDeclarations(resourceProtocol model.Protocol) protocol.Declarations {
	id := contract.Schema{
		Type:         model.UnionType,
		UnionMembers: map[string]contract.Schema{"string": {Type: model.StringType}, "integer": {Type: model.IntegerType}, "User": {Ref: "UserName"}},
	}
	userName := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"name": {Type: model.StringType}}}
	payload := contract.Schema{Type: model.AnyType}
	event := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"id":       id,
		"payload":  {Ref: "Payload"},
		"metadata": {Type: model.MapType, Values: &contract.Schema{Type: model.AnyType}},
	}}

	return protocol.Declarations{
		Resources: []protocol.ResourceDeclaration{rulesResource(resourceProtocol, "Event")},
		Schemas: []protocol.SchemaDeclaration{
			{Source: "web.yaml", Namespace: model.YAMLNamespace, Name: "Event", Schema: event},
			{Source: "web.yaml", Namespace: model.YAMLNamespace, Name: "Payload", Schema: payload},
			{Source: "web.yaml", Namespace: model.YAMLNamespace, Name: "UserName", Schema: userName},
		},
		Catalog: map[string]contract.SchemasMap{model.YAMLNamespace: {"Event": event, "Payload": payload, "UserName": userName}},
	}
}

func TestRules_InlineMembersAndAnyGraphQLReaches_AreRefusedWhereWritten(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "member.inline_not_allowed", Path: "schemas;Event;properties;id;members;integer", Source: "web.yaml", Details: map[string]any{"member": "integer"}},
		{ErrorCode: "member.inline_not_allowed", Path: "schemas;Event;properties;id;members;string", Source: "web.yaml", Details: map[string]any{"member": "string"}},
		{ErrorCode: "schema.any_not_allowed", Path: "schemas;Event;properties;metadata;values;type", Source: "web.yaml"},
		{ErrorCode: "schema.any_not_allowed", Path: "schemas;Payload;type", Source: "web.yaml"},
	}, rulesViolations(inlineMemberAndAnyDeclarations(graphqlmodel.Protocol)))
}

func TestRules_InlineMembersAndAnyAnotherProtocolReaches_AreAllowed(t *testing.T) {
	assert.Empty(t, rulesViolations(inlineMemberAndAnyDeclarations("rest")))
}

func argumentsViolations(t *testing.T, consumer string) []violation.Violation {
	t.Helper()

	interpreter := contractfiles.NewInterpreter(
		protocol.NewRegistry([]protocol.Protocol{restcontracts.New(), graphqlcontracts.New()}),
		[]contractfiles.FileFormat{graphqlcontracts.NewSDLFormat()},
	)

	_, violations, readErr := interpreter.ToViolations([]model.ContractFile{{Source: "petstore_web.yaml", Content: consumer}})
	require.NoError(t, readErr)

	return violations
}

func TestRules_ArgumentsOfAConsumedFieldNamingAnythingButAnObject_AreRefusedWithTheTypeTheyName(t *testing.T) {
	cases := map[string]struct {
		arguments string
		schemas   string
		details   map[string]any
	}{
		"a string": {
			arguments: "PetId",
			schemas:   "  PetId: {type: string}\n",
			details:   map[string]any{"schema": "PetId", "reason": "not_object", "type": "string"},
		},
		"a ref to an array": {
			arguments: "PetArgs",
			schemas:   "  PetArgs: {ref: PetIds}\n  PetIds: {type: array, items: {type: string}}\n",
			details:   map[string]any{"schema": "PetArgs", "reason": "not_object", "type": "array"},
		},
		"a nullable object": {
			arguments: "MaybeArgs",
			schemas:   "  MaybeArgs: {type: object, nullable: true, properties: {id: {type: string}}}\n",
			details:   map[string]any{"schema": "MaybeArgs", "reason": "nullable"},
		},
		"a nullable ref to an object": {
			arguments: "MaybeArgs",
			schemas:   "  MaybeArgs: {ref: PetArgs, nullable: true}\n  PetArgs: {type: object, properties: {id: {type: string}}}\n",
			details:   map[string]any{"schema": "MaybeArgs", "reason": "nullable"},
		},
		"an object naming a GraphQL type": {
			arguments: "PetArgs",
			schemas:   "  PetArgs: {type: object, name: PetFilter, properties: {id: {type: string}}}\n",
			details:   map[string]any{"schema": "PetArgs", "reason": "named", "name": "PetFilter"},
		},
		"a ref to an object naming a GraphQL type": {
			arguments: "PetArgs",
			schemas:   "  PetArgs: {ref: Filter}\n  Filter: {type: object, name: PetFilter, properties: {id: {type: string}}}\n",
			details:   map[string]any{"schema": "PetArgs", "reason": "named", "name": "PetFilter"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			consumer := "contract: bidirekt\nconsumes:\n  petstore_api:\n    graphql:\n      query:\n        pet: {arguments: " + tc.arguments + ", returns: Pet}\n" +
				"schemas:\n  Pet: {type: object, properties: {name: {type: string}}}\n" + tc.schemas

			assert.Equal(t, []violation.Violation{{
				ErrorCode: "schema.arguments_not_object",
				Path:      "consumes;petstore_api;graphql;query;pet;arguments",
				Source:    "petstore_web.yaml",
				Details:   tc.details,
			}}, argumentsViolations(t, consumer))
		})
	}
}

func TestRules_ArgumentsOfAPropertyNamingAnythingButAnObject_AreRefusedWhereWritten(t *testing.T) {
	cases := map[string]struct {
		schemas string
		details map[string]any
	}{
		"an integer": {
			schemas: "  ReviewsArgs: {type: integer}\n",
			details: map[string]any{"schema": "ReviewsArgs", "reason": "not_object", "type": "integer"},
		},
		"a ref to a nullable object": {
			schemas: "  ReviewsArgs: {ref: MaybeArgs}\n  MaybeArgs: {type: object, nullable: true, properties: {first: {type: integer}}}\n",
			details: map[string]any{"schema": "ReviewsArgs", "reason": "nullable"},
		},
		"an object naming a GraphQL type": {
			schemas: "  ReviewsArgs: {type: object, name: ReviewFilter, properties: {first: {type: integer}}}\n",
			details: map[string]any{"schema": "ReviewsArgs", "reason": "named", "name": "ReviewFilter"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			consumer := "contract: bidirekt\nconsumes:\n  petstore_api:\n    graphql:\n      query:\n        pet: {returns: Pet}\n" +
				"schemas:\n  Pet:\n    type: object\n    properties:\n      reviews: {type: array, items: {type: string}, arguments: ReviewsArgs}\n" + tc.schemas

			assert.Equal(t, []violation.Violation{{
				ErrorCode: "schema.arguments_not_object",
				Path:      "schemas;Pet;properties;reviews;arguments",
				Source:    "petstore_web.yaml",
				Details:   tc.details,
			}}, argumentsViolations(t, consumer))
		})
	}
}

func TestRules_ArgumentsNamingANonNullableObject_AreAllowed(t *testing.T) {
	assert.Empty(t, argumentsViolations(t, `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: Pet}
        pets: {returns: PetList}
schemas:
  PetArgs: {ref: IdArgs}
  IdArgs: {type: object, properties: {id: {type: string}}}
  PetList: {type: array, items: {ref: Pet}}
  Pet:
    type: object
    properties:
      reviews: {type: array, items: {type: string}, arguments: ReviewsArgs}
  ReviewsArgs: {type: object, properties: {first: {type: integer}}}
`))
}

func TestRules_ArgumentsAnotherProtocolReaches_AreRefusedAsNotAllowedOnly(t *testing.T) {
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "schema.arguments_not_allowed",
		Path:      "schemas;Pet;properties;reviews;arguments",
		Source:    "petstore_web.yaml",
		Details:   map[string]any{"protocol": "rest"},
	}}, argumentsViolations(t, `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      reviews: {type: array, items: {type: string}, arguments: ReviewsArgs}
  ReviewsArgs: {type: integer}
`))
}

func TestRules_ANamedInputObjectInsideTheArguments_IsAllowed(t *testing.T) {
	assert.Empty(t, argumentsViolations(t, `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pets: {arguments: PetsArgs, returns: PetList}
schemas:
  PetsArgs: {type: object, properties: {filter: {ref: Filter}, status: {type: enum, name: PetStatus, members: [SOLD]}}}
  Filter: {type: object, name: PetFilter, properties: {name: {type: scalar, name: String}}}
  PetList: {type: array, items: {type: object, name: Pet, properties: {id: {type: scalar, name: ID}}}}
`))
}

func TestRules_ANamedObjectOrEnumAnotherProtocolReaches_IsRefusedLikeAKeyOfAnotherType(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet", Source: "petstore_web.yaml", Details: map[string]any{"key": "name", "type": "object"}},
		{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet;properties;status", Source: "petstore_web.yaml", Details: map[string]any{"key": "name", "type": "enum"}},
	}, argumentsViolations(t, `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet
schemas:
  Pet: {type: object, name: Pet, properties: {status: {type: enum, name: PetStatus, members: [SOLD]}}}
`))
}

func typenameConsumer(typename, schemas string) string {
	return "contract: bidirekt\nconsumes:\n  petstore_api:\n    graphql:\n      query:\n        pet: {returns: Pet}\n" +
		"schemas:\n  Pet:\n    type: object\n    properties:\n      __typename: " + typename + "\n      name: {type: string}\n" + schemas
}

func TestRules_ATypenameThatIsNeitherAStringNorAnEnum_IsRefusedWithTheTypeItNames(t *testing.T) {
	cases := map[string]struct {
		typename string
		schemas  string
		typeName string
	}{
		"an object":           {typename: "{type: object, properties: {name: {type: string}}}", typeName: "object"},
		"an integer":          {typename: "{type: integer}", typeName: "integer"},
		"a ref to an integer": {typename: "{ref: PetName}", schemas: "  PetName: {type: integer}\n", typeName: "integer"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, []violation.Violation{{
				ErrorCode: "schema.typename_not_string_or_enum",
				Path:      "schemas;Pet;properties;__typename",
				Source:    "petstore_web.yaml",
				Details:   map[string]any{"type": tc.typeName},
			}}, argumentsViolations(t, typenameConsumer(tc.typename, tc.schemas)))
		})
	}
}

func TestRules_ATypenameThatIsAnEnumOrAString_IsAllowedInPlaceOrByRef(t *testing.T) {
	cases := map[string]struct{ typename, schemas string }{
		"an enum in place":  {typename: "{type: enum, members: [Pet]}"},
		"an enum by ref":    {typename: "{ref: PetTypename}", schemas: "  PetTypename: {type: enum, members: [Pet]}\n"},
		"a string in place": {typename: "{type: string}"},
		"a string by ref":   {typename: "{ref: PetTypename}", schemas: "  PetTypename: {type: string}\n"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, argumentsViolations(t, typenameConsumer(tc.typename, tc.schemas)))
		})
	}
}

func TestRules_ATypenameAnotherProtocolReaches_IsRefusedWhereWritten(t *testing.T) {
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "schema.typename_not_allowed",
		Path:      "schemas;Pet;properties;__typename",
		Source:    "petstore_web.yaml",
		Details:   map[string]any{"protocol": "rest"},
	}}, argumentsViolations(t, `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet
schemas:
  Pet:
    type: object
    properties:
      __typename: {type: enum, members: [Pet]}
      name: {type: string}
`))
}

func TestRules_AGraphQLConsumerWritingAnInlineMemberAndAny_IsRefusedWhereWritten(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "member.inline_not_allowed", Path: "schemas;Pet;properties;id;members;string", Source: "petstore_web.yaml", Details: map[string]any{"member": "string"}},
		{ErrorCode: "schema.any_not_allowed", Path: "schemas;Pet;properties;payload;type", Source: "petstore_web.yaml"},
	}, argumentsViolations(t, `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {returns: Pet}
schemas:
  Pet:
    type: object
    properties:
      id:
        type: union
        members:
          string: {type: string}
          dog: {ref: Dog}
      payload: {type: any}
  Dog: {type: object, properties: {name: {type: string}}}
`))
}

func TestRules_AnyAndAnInlineMemberInsideAFieldsArguments_AreRefusedWhereWritten(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "member.inline_not_allowed", Path: "schemas;ReviewsArgs;properties;author;members;string", Source: "petstore_web.yaml", Details: map[string]any{"member": "string"}},
		{ErrorCode: "schema.any_not_allowed", Path: "schemas;ReviewsArgs;properties;filter;type", Source: "petstore_web.yaml"},
	}, argumentsViolations(t, `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {returns: Pet}
schemas:
  Pet:
    type: object
    properties:
      reviews: {type: array, items: {type: string}, arguments: ReviewsArgs}
  ReviewsArgs:
    type: object
    properties:
      filter: {type: any}
      author:
        type: union
        members:
          string: {type: string}
          user: {ref: User}
  User: {type: object, properties: {name: {type: string}}}
`))
}
