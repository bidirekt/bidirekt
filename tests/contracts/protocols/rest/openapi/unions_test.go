package openapi_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/protocols/rest/openapi"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
)

// unionsDocument answers GET /subject with the component Subject; components is written at column 0.
func unionsDocument(components string) string {
	lines := strings.Split(strings.TrimRight(components, "\n"), "\n")
	for index, line := range lines {
		lines[index] = "    " + line
	}

	return `openapi: 3.1.0
paths:
  /subject:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Subject'}
components:
  schemas:
` + strings.Join(lines, "\n") + "\n"
}

func unionSchemas(t *testing.T, components string) map[string]contract.Schema {
	t.Helper()

	declarations, violations, err := openapi.NewFormat().ToDeclarations(
		[]model.ContractFile{{Source: "openapi.yaml", Content: unionsDocument(components)}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	schemas := map[string]contract.Schema{}
	for _, declaration := range declarations.Schemas {
		schemas[declaration.Name] = declaration.Schema
	}

	return schemas
}

func unionMembers(t *testing.T, components string) map[string]contract.Schema {
	t.Helper()

	subject := unionSchemas(t, components)["Subject"]
	require.Equal(t, model.UnionType, subject.Type)

	return subject.UnionMembers
}

const unionsPayments = `Card: {type: object, properties: {number: {type: string}}}
Cash: {type: object, properties: {amount: {type: number}}}
`

func TestUnions_DiscriminatorMapping_NamesMembers_ByNameOrByRef(t *testing.T) {
	members := unionMembers(t, `Subject:
  oneOf:
    - $ref: '#/components/schemas/Card'
    - $ref: '#/components/schemas/Cash'
  discriminator:
    propertyName: kind
    mapping:
      card: Card
      cash: '#/components/schemas/Cash'
`+unionsPayments)

	assert.Equal(t, map[string]contract.Schema{"card": {Ref: "Card"}, "cash": {Ref: "Cash"}}, members)
}

func TestUnions_AMappingToNothingOrOutside_IsRefusedAtTheMapping(t *testing.T) {
	_, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: unionsDocument(`Subject:
  oneOf:
    - $ref: '#/components/schemas/Card'
  discriminator:
    propertyName: kind
    mapping:
      card: Card
      ghost: Ghost
      remote: 'remote.yaml#/Card'
      lost: '#/components/schemas/Lost'
` + unionsPayments)}}, protocol.Declarations{})

	require.NoError(t, err)

	location := "components;schemas;Subject;discriminator;mapping;"
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "openapi.ref_unresolved", Path: location + "ghost", Source: "openapi.yaml", Details: map[string]any{"ref": "Ghost"}},
		{ErrorCode: "openapi.ref_unresolved", Path: location + "lost", Source: "openapi.yaml", Details: map[string]any{"ref": "#/components/schemas/Lost"}},
		{ErrorCode: "openapi.ref_external", Path: location + "remote", Source: "openapi.yaml", Details: map[string]any{"ref": "remote.yaml#/Card"}},
	}, violations)
}

func TestUnions_InlineMembers_AreNamedByTheirDiscriminatorValue_ThenTheirTitle(t *testing.T) {
	members := unionMembers(t, `Subject:
  discriminator: {propertyName: kind}
  oneOf:
    - {type: object, properties: {kind: {const: card}, number: {type: string}}}
    - {type: object, properties: {kind: {enum: [cash]}, amount: {type: number}}}
    - {type: object, title: voucher, properties: {code: {type: string}}}
`)

	assert.Equal(t, map[string]contract.Schema{
		"card": {Type: model.ObjectType, Properties: map[string]contract.Schema{
			"kind": {Type: model.EnumType, Members: []string{"card"}, Optional: true}, "number": {Type: model.StringType, Optional: true},
		}},
		"cash": {Type: model.ObjectType, Properties: map[string]contract.Schema{
			"kind": {Type: model.EnumType, Members: []string{"cash"}, Optional: true}, "amount": {Type: model.NumberType, Optional: true},
		}},
		"voucher": {Type: model.ObjectType, Properties: map[string]contract.Schema{"code": {Type: model.StringType, Optional: true}}},
	}, members)
}

func TestUnions_RefMembers_AreNamedByTheirComponent_PrimitivesByTheirType_OthersByPosition(t *testing.T) {
	members := unionMembers(t, `Subject:
  anyOf:
    - $ref: '#/components/schemas/Card'
    - {type: string, format: uuid}
    - {type: number, format: double}
    - {type: array, items: {type: string}}
`+unionsPayments)

	assert.Equal(t, map[string]contract.Schema{
		"Card":   {Ref: "Card"},
		"string": {Type: model.StringType},
		"float":  {Type: model.FloatType},
		"4":      {Type: model.ArrayType, Items: &contract.Schema{Type: model.StringType}},
	}, members)
}

func TestUnions_ATypeList_IsTheSameUnionAsOneOfItsTypes(t *testing.T) {
	expected := contract.Schema{Type: model.UnionType, UnionMembers: map[string]contract.Schema{
		"string":  {Type: model.StringType},
		"integer": {Type: model.IntegerType},
	}}

	assert.Equal(t, expected, unionSchemas(t, "Subject: {type: [string, integer]}")["Subject"])
	assert.Equal(t, expected, unionSchemas(t, "Subject: {oneOf: [{type: string}, {type: integer}]}")["Subject"])

	expected.Nullable = true
	assert.Equal(t, expected, unionSchemas(t, `Subject: {type: [string, "null", integer]}`)["Subject"])
}

func TestUnions_IdenticalPrimitives_AreOneMember_AndOtherSharedNamesFallBackToPositions(t *testing.T) {
	assert.Equal(t, contract.Schema{Type: model.StringType}, unionSchemas(t, "Subject: {oneOf: [{type: string, format: date}, {type: string}]}")["Subject"])

	members := unionMembers(t, `Subject:
  oneOf:
    - {type: string}
    - {type: string, format: email}
    - {title: entry, type: object, properties: {a: {type: string}}}
    - {title: entry, type: object, properties: {b: {type: string}}}
`)

	assert.Equal(t, map[string]contract.Schema{
		"string": {Type: model.StringType},
		"3":      {Type: model.ObjectType, Properties: map[string]contract.Schema{"a": {Type: model.StringType, Optional: true}}},
		"4":      {Type: model.ObjectType, Properties: map[string]contract.Schema{"b": {Type: model.StringType, Optional: true}}},
	}, members)
}

func TestUnions_AMemberNamedByPosition_TakesTheNextPositionNoOtherMemberIsNamed(t *testing.T) {
	members := unionMembers(t, `Subject:
  oneOf:
    - $ref: '#/components/schemas/Card'
    - $ref: '#/components/schemas/Cash'
    - {type: object, properties: {code: {type: string}}}
    - {type: object, properties: {iban: {type: string}}}
  discriminator:
    propertyName: kind
    mapping:
      "3": Card
      "4": Cash
`+unionsPayments)

	assert.Equal(t, map[string]contract.Schema{
		"3": {Ref: "Card"},
		"4": {Ref: "Cash"},
		"5": {Type: model.ObjectType, Properties: map[string]contract.Schema{"code": {Type: model.StringType, Optional: true}}},
		"6": {Type: model.ObjectType, Properties: map[string]contract.Schema{"iban": {Type: model.StringType, Optional: true}}},
	}, members)
}

const unionsPets = `Pet:
  type: object
  required: [petType, name]
  properties:
    petType: {type: string}
    name: {type: string}
  discriminator:
    propertyName: petType
    mapping:
      dog: '#/components/schemas/Dog'
      cat: Cat
Dog:
  allOf:
    - $ref: '#/components/schemas/Pet'
    - type: object
      required: [bark]
      properties:
        bark: {type: boolean}
Cat:
  allOf:
    - $ref: '#/components/schemas/Pet'
    - properties:
        lives: {type: integer}
`

func TestUnions_ARefToAnInheritanceBase_IsAUnionOfItsChildren_DeclaringTheBaseProperties(t *testing.T) {
	schemas := unionSchemas(t, "Subject: {$ref: '#/components/schemas/Pet'}\n"+unionsPets)

	baseProperties := map[string]contract.Schema{"petType": {Type: model.StringType}, "name": {Type: model.StringType}}
	assert.Equal(t, contract.Schema{
		Type:         model.UnionType,
		Properties:   baseProperties,
		UnionMembers: map[string]contract.Schema{"dog": {Ref: "Dog"}, "cat": {Ref: "Cat"}},
	}, schemas["Pet"])
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"petType": {Type: model.StringType}, "name": {Type: model.StringType}, "bark": {Type: model.BooleanType},
	}}, schemas["Dog"])
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"petType": {Type: model.StringType}, "name": {Type: model.StringType}, "lives": {Type: model.IntegerType, Optional: true},
	}}, schemas["Cat"])
}

func TestUnions_ADirectRefToAChild_IsTheMergedChild(t *testing.T) {
	schemas := unionSchemas(t, "Subject: {$ref: '#/components/schemas/Dog'}\n"+unionsPets)

	assert.Equal(t, contract.Schema{Ref: "Dog"}, schemas["Subject"])
	assert.Equal(t, model.ObjectType, schemas["Dog"].Type)
	assert.NotContains(t, schemas, "Pet")
}

func TestUnions_WithoutMapping_TheChildrenAreTheComponentsWhoseAllOfRefersToTheBase(t *testing.T) {
	schemas := unionSchemas(t, `Subject: {$ref: '#/components/schemas/Pet'}
Pet:
  type: object
  properties: {name: {type: string}}
  discriminator: {propertyName: petType}
Dog:
  allOf: [{$ref: '#/components/schemas/Pet'}]
Cat:
  allOf: [{$ref: '#/components/schemas/Pet'}, {properties: {lives: {type: integer}}}]
Owner:
  properties: {pet: {$ref: '#/components/schemas/Pet'}}
`)

	assert.Equal(t, map[string]contract.Schema{"Cat": {Ref: "Cat"}, "Dog": {Ref: "Dog"}}, schemas["Pet"].UnionMembers)
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"name": {Type: model.StringType, Optional: true}}}, schemas["Dog"])
}

func TestUnions_ABaseWithoutChildren_StaysAnObject(t *testing.T) {
	schemas := unionSchemas(t, `Subject: {$ref: '#/components/schemas/Pet'}
Pet:
  type: object
  properties: {name: {type: string}}
  discriminator: {propertyName: name}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"name": {Type: model.StringType, Optional: true}}}, schemas["Pet"])
}

func TestUnions_AnInheritanceBaseSent_DeclaresOnlyItsMembers(t *testing.T) {
	content := `openapi: 3.1.0
paths:
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Pet'}
      responses:
        "204": {}
components:
  schemas:
` + "    " + strings.ReplaceAll(strings.TrimRight(unionsPets, "\n"), "\n", "\n    ") + "\n"

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: content}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	for _, declaration := range declarations.Schemas {
		if declaration.Name == "Pet" {
			assert.Equal(t, "openapi_request", declaration.Namespace)
			assert.Equal(t, contract.Schema{
				Type:         model.UnionType,
				UnionMembers: map[string]contract.Schema{"dog": {Ref: "Dog"}, "cat": {Ref: "Cat"}},
			}, declaration.Schema)

			return
		}
	}

	t.Fatal("no schema Pet")
}

func TestUnions_PrimitiveMembersOfDifferentTypesSharingATitle_StayApart(t *testing.T) {
	assert.Equal(t, map[string]contract.Schema{
		"1": {Type: model.StringType},
		"2": {Type: model.IntegerType},
	}, unionMembers(t, "Subject: {oneOf: [{type: string, title: code}, {type: integer, title: code}]}"))
}

func TestUnions_AMappingListingTheBase_MakesTheBaseObjectAMember(t *testing.T) {
	schemas := unionSchemas(t, `Subject: {$ref: '#/components/schemas/Pet'}
Pet:
  type: object
  required: [petType]
  properties:
    petType: {type: string}
  discriminator:
    propertyName: petType
    mapping:
      pet: Pet
      dog: Dog
Dog:
  allOf:
    - $ref: '#/components/schemas/Pet'
    - properties:
        bark: {type: boolean}
`)

	baseProperties := map[string]contract.Schema{"petType": {Type: model.StringType}}
	assert.Equal(t, contract.Schema{
		Type:       model.UnionType,
		Properties: baseProperties,
		UnionMembers: map[string]contract.Schema{
			"pet": {Type: model.ObjectType, Properties: baseProperties},
			"dog": {Ref: "Dog"},
		},
	}, schemas["Pet"])
}

func TestUnions_ABaseMappingAComponentThatDoesNotExist_IsRefusedOnceAtTheMapping(t *testing.T) {
	_, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: unionsDocument(`Subject: {$ref: '#/components/schemas/Pet'}
Pet:
  type: object
  properties:
    petType: {type: string}
  discriminator:
    propertyName: petType
    mapping:
      dog: Dog
      ghost: Ghost
Dog:
  allOf:
    - $ref: '#/components/schemas/Pet'
    - properties:
        bark: {type: boolean}
`)}}, protocol.Declarations{})

	require.NoError(t, err)
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.ref_unresolved",
		Path:      "components;schemas;Pet;discriminator;mapping;ghost",
		Source:    "openapi.yaml",
		Details:   map[string]any{"ref": "Ghost"},
	}}, violations)
}
