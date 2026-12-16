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

// schemasDocument answers GET /subject with the component Subject and takes it in POST /subject; components is written
// at column 0.
func schemasDocument(components string) string {
	return `openapi: 3.1.0
paths:
  /subject:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Subject'}
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Subject'}
      responses:
        "204": {}
components:
  schemas:
` + indented(components, "    ")
}

func indented(text, indent string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for index, line := range lines {
		lines[index] = indent + line
	}

	return strings.Join(lines, "\n") + "\n"
}

func schemasIn(t *testing.T, components string) (request, response map[string]contract.Schema) {
	t.Helper()

	declarations, violations, err := openapi.NewFormat().ToDeclarations(
		[]model.ContractFile{{Source: "openapi.yaml", Content: schemasDocument(components)}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	request, response = map[string]contract.Schema{}, map[string]contract.Schema{}
	for _, declaration := range declarations.Schemas {
		assert.Equal(t, "openapi.yaml", declaration.Source)
		assert.False(t, declaration.KeepUnreached)

		switch declaration.Namespace {
		case "openapi_request":
			request[declaration.Name] = declaration.Schema
		case "openapi_response":
			response[declaration.Name] = declaration.Schema
		default:
			t.Fatalf("unexpected namespace %q", declaration.Namespace)
		}
	}

	return request, response
}

func subjectOf(t *testing.T, components string) contract.Schema {
	t.Helper()

	request, response := schemasIn(t, components)
	assert.Equal(t, request["Subject"], response["Subject"])

	return response["Subject"]
}

func anySchema() *contract.Schema {
	return &contract.Schema{Type: model.AnyType}
}

func TestSchemas_AnObjectsProperties_AreOptionalUnlessRequired_AndARequiredNameWithoutPropertyIsIgnored(t *testing.T) {
	expected := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"id":   {Type: model.StringType},
		"name": {Type: model.StringType, Optional: true},
	}}

	assert.Equal(t, expected, subjectOf(t, `Subject:
  type: object
  required: [id, ghost]
  properties:
    id: {type: string}
    name: {type: string}
`))
	assert.Equal(t, expected, subjectOf(t, `Subject:
  required: [id]
  properties:
    id: {type: string}
    name: {type: string}
  additionalProperties: {type: integer}
`))
}

func TestSchemas_AnObjectWithoutProperties_IsAMap(t *testing.T) {
	cases := map[string]contract.Schema{
		"Subject: {type: object}":                                           {Type: model.MapType, Values: anySchema()},
		"Subject: {type: object, additionalProperties: true}":               {Type: model.MapType, Values: anySchema()},
		"Subject: {type: object, additionalProperties: {type: integer}}":    {Type: model.MapType, Values: &contract.Schema{Type: model.IntegerType}},
		"Subject: {additionalProperties: {type: array, items: {}}}":         {Type: model.MapType, Values: &contract.Schema{Type: model.ArrayType, Items: anySchema()}},
		"Subject: {type: object, properties: {}, additionalProperties: {}}": {Type: model.MapType, Values: anySchema()},
	}

	for components, expected := range cases {
		assert.Equal(t, expected, subjectOf(t, components), components)
	}
}

func TestSchemas_AnEmptySchema_IsAny_AndAnArrayWithoutItemsHoldsAny(t *testing.T) {
	assert.Equal(t, contract.Schema{Type: model.AnyType}, subjectOf(t, "Subject: {}"))
	assert.Equal(t, contract.Schema{Type: model.AnyType}, subjectOf(t, "Subject: {description: anything, example: 1}"))
	assert.Equal(t, contract.Schema{Type: model.ArrayType, Items: anySchema()}, subjectOf(t, "Subject: {type: array}"))
	assert.Equal(t, contract.Schema{Type: model.ArrayType, Items: &contract.Schema{Type: model.StringType}},
		subjectOf(t, "Subject: {type: array, items: {type: string}, minItems: 1}"))
}

func TestSchemas_Primitives_KeepTheirType_AndOnlyFloatAndDoubleMakeAFloat(t *testing.T) {
	cases := map[string]string{
		"{type: string, format: date-time, pattern: '^a', minLength: 1}": model.StringType,
		"{type: boolean, default: true}":                                 model.BooleanType,
		"{type: integer, format: int64, minimum: 0}":                     model.IntegerType,
		"{type: number}":                  model.NumberType,
		"{type: number, format: decimal}": model.NumberType,
		"{type: number, format: float}":   model.FloatType,
		"{type: number, format: double}":  model.FloatType,
	}

	for written, expected := range cases {
		assert.Equal(t, contract.Schema{Type: expected}, subjectOf(t, "Subject: "+written), written)
	}
}

func TestSchemas_EnumsAndConstsOfStrings_AreEnums_OthersTheirBaseType(t *testing.T) {
	cases := map[string]contract.Schema{
		"{type: string, enum: [available, sold]}": {Type: model.EnumType, Members: []string{"available", "sold"}},
		"{enum: [available, sold]}":               {Type: model.EnumType, Members: []string{"available", "sold"}},
		"{type: string, const: available}":        {Type: model.EnumType, Members: []string{"available"}},
		"{const: available}":                      {Type: model.EnumType, Members: []string{"available"}},
		"{type: integer, enum: [1, 2]}":           {Type: model.IntegerType},
		"{type: integer, const: 1}":               {Type: model.IntegerType},
		"{type: string, enum: [a, 1]}":            {Type: model.StringType},
		"{enum: [1, 2]}":                          {Type: model.AnyType},
	}

	for written, expected := range cases {
		assert.Equal(t, expected, subjectOf(t, "Subject: "+written), written)
	}
}

func TestSchemas_EveryNullableForm_IsNullable(t *testing.T) {
	cases := map[string]contract.Schema{
		"{type: string, enum: [a, b, null]}":                            {Type: model.EnumType, Members: []string{"a", "b"}, Nullable: true},
		"{type: string, nullable: true}":                                {Type: model.StringType, Nullable: true},
		`{type: [string, "null"]}`:                                      {Type: model.StringType, Nullable: true},
		`{oneOf: [{type: string}, {type: "null"}]}`:                     {Type: model.StringType, Nullable: true},
		`{anyOf: [{type: "null"}, {$ref: '#/components/schemas/Pet'}]}`: {Ref: "Pet", Nullable: true},
		"{allOf: [{$ref: '#/components/schemas/Pet'}], nullable: true}": {Ref: "Pet", Nullable: true},
		"{$ref: '#/components/schemas/Pet', nullable: true}":            {Ref: "Pet", Nullable: true},
		`{$ref: '#/components/schemas/Pet', type: [object, "null"]}`:    {Ref: "Pet", Nullable: true},
	}

	for written, expected := range cases {
		assert.Equal(t, expected, subjectOf(t, "Subject: "+written+"\nPet: {type: string}"), written)
	}
}

func TestSchemas_KeywordsBesideARef_AreNotCarried(t *testing.T) {
	assert.Equal(t, contract.Schema{Ref: "Pet"}, subjectOf(t, `Subject: {$ref: '#/components/schemas/Pet', description: a pet, maxLength: 3}
Pet: {type: string}`))
}

func TestSchemas_ARef_ReachesTheComponent_AndOnlyReachedComponentsAreDeclared(t *testing.T) {
	request, response := schemasIn(t, `Subject:
  type: object
  properties:
    owner: {$ref: '#/components/schemas/Owner'}
Owner: {type: object, properties: {name: {type: string}}}
Unused: {type: string}
`)

	owner := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"name": {Type: model.StringType, Optional: true}}}
	assert.Equal(t, map[string]contract.Schema{
		"Subject": {Type: model.ObjectType, Properties: map[string]contract.Schema{"owner": {Ref: "Owner", Optional: true}}},
		"Owner":   owner,
	}, response)
	assert.Equal(t, response, request)
}

func TestSchemas_ADeepPointer_IsConvertedInline(t *testing.T) {
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"owner": {Type: model.ObjectType, Optional: true, Properties: map[string]contract.Schema{"name": {Type: model.StringType}}},
	}}, subjectOf(t, `Subject:
  properties:
    owner: {$ref: '#/components/schemas/Pet/properties/owner'}
Pet:
  properties:
    owner: {type: object, required: [name], properties: {name: {type: string}}}
`))
}

func TestSchemas_AllOf_MergesPropertiesAndRequired_KeepingNestedRefs_AndJoiningSiblings(t *testing.T) {
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"id":    {Type: model.IntegerType},
		"owner": {Ref: "Owner", Optional: true},
		"name":  {Type: model.StringType},
		"tag":   {Type: model.StringType, Optional: true},
		"color": {Type: model.StringType},
	}}, subjectOf(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/Base'
    - type: object
      required: [name]
      properties:
        name: {type: string}
        tag: {type: string}
  required: [color]
  properties:
    color: {type: string}
Base:
  type: object
  required: [id]
  properties:
    id: {type: integer}
    owner: {$ref: '#/components/schemas/Owner'}
Owner: {type: object, properties: {name: {type: string}}}
`))
}

func TestSchemas_AllOfRequiringABaseProperty_MakesItRequired(t *testing.T) {
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"id": {Type: model.IntegerType},
	}}, subjectOf(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/Base'
    - required: [id]
Base: {type: object, properties: {id: {type: integer}}}
`))
}

func TestSchemas_AllOfDeclaringAPropertyWithTwoTypes_IsRefusedAtTheAllOf(t *testing.T) {
	_, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: schemasDocument(`Subject:
  allOf:
    - $ref: '#/components/schemas/Base'
    - properties:
        id: {type: integer}
Base: {properties: {id: {type: string}}}
`)}}, protocol.Declarations{})

	require.NoError(t, err)
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.allof_conflict",
		Path:      "components;schemas;Subject;allOf",
		Source:    "openapi.yaml",
		Details:   map[string]any{"property": "id", "types": []string{"string", "integer"}},
	}}, violations)
}

func TestSchemas_ASelfReferencingModel_Converts(t *testing.T) {
	_, response := schemasIn(t, `Subject: {$ref: '#/components/schemas/Category'}
Category:
  type: object
  properties:
    name: {type: string}
    parent:
      allOf: [{$ref: '#/components/schemas/Category'}]
      nullable: true
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"name":   {Type: model.StringType, Optional: true},
		"parent": {Ref: "Category", Optional: true, Nullable: true},
	}}, response["Category"])
}

func TestSchemas_PropertiesBesideOneOf_AreAUnionDeclaringThem(t *testing.T) {
	assert.Equal(t, contract.Schema{
		Type:       model.UnionType,
		Properties: map[string]contract.Schema{"id": {Type: model.StringType}},
		UnionMembers: map[string]contract.Schema{
			"Card": {Ref: "Card"},
			"Cash": {Ref: "Cash"},
		},
	}, subjectOf(t, `Subject:
  required: [id]
  properties:
    id: {type: string}
  oneOf:
    - $ref: '#/components/schemas/Card'
    - $ref: '#/components/schemas/Cash'
Card: {type: object, properties: {number: {type: string}}}
Cash: {type: object, properties: {amount: {type: number}}}
`))
}

func TestSchemas_ReadOnlyAndWriteOnlyProperties_StayOnTheirSide(t *testing.T) {
	request, response := schemasIn(t, `Subject:
  type: object
  required: [id, password, name]
  properties:
    id: {type: integer, readOnly: true}
    password: {type: string, writeOnly: true}
    name: {type: string}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"password": {Type: model.StringType},
		"name":     {Type: model.StringType},
	}}, request["Subject"])
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"id":   {Type: model.IntegerType},
		"name": {Type: model.StringType},
	}}, response["Subject"])
}

func TestSchemas_NamesWithReservedCharacters_KeepTheirSpelling(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  type: object
  properties:
    user.name: {type: string}
    card: {$ref: '#/components/schemas/com.acme.Card'}
com.acme.Card: {type: string}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"user.name": {Type: model.StringType, Optional: true},
		"card":      {Ref: "com.acme.Card", Optional: true},
	}}, response["Subject"])
	assert.Equal(t, contract.Schema{Type: model.StringType}, response["com.acme.Card"])
}

func TestSchemas_BooleanSchemas_AreAny_AndAFalseAdditionalPropertiesWithoutPropertiesIsAnEmptyObject(t *testing.T) {
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"extra": {Type: model.AnyType, Optional: true},
	}}, subjectOf(t, "Subject: {properties: {extra: true}}"))
	assert.Equal(t, contract.Schema{Type: model.ObjectType}, subjectOf(t, "Subject: {type: object, additionalProperties: false}"))
}

func allOfViolations(t *testing.T, components string) []violation.Violation {
	t.Helper()

	_, violations, err := openapi.NewFormat().ToDeclarations(
		[]model.ContractFile{{Source: "openapi.yaml", Content: schemasDocument(components)}}, protocol.Declarations{})
	require.NoError(t, err)

	return violations
}

func allOfOf(first, second string) string {
	return "Subject: {allOf: [{properties: {value: " + first + "}}, {properties: {value: " + second + "}}]}"
}

func TestSchemas_AllOfRefiningAProperty_KeepsTheNarrowerSchema(t *testing.T) {
	cases := []struct {
		first, second string
		expected      contract.Schema
	}{
		{"{type: string}", "{type: string, enum: [a, b]}", contract.Schema{Type: model.EnumType, Members: []string{"a", "b"}}},
		{"{type: string, enum: [a, b]}", "{type: string}", contract.Schema{Type: model.EnumType, Members: []string{"a", "b"}}},
		{"{type: string}", "{const: dog}", contract.Schema{Type: model.EnumType, Members: []string{"dog"}}},
		{"{enum: [a, b, c]}", "{enum: [c, d, b]}", contract.Schema{Type: model.EnumType, Members: []string{"b", "c"}}},
		{"{type: number}", "{type: number, format: double}", contract.Schema{Type: model.FloatType}},
		{"{type: number, format: float}", "{type: number}", contract.Schema{Type: model.FloatType}},
		{"{type: number}", "{type: integer}", contract.Schema{Type: model.IntegerType}},
		{"{type: object}", "{properties: {a: {type: string}}}", contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
			"a": {Type: model.StringType, Optional: true},
		}}},
		{"{}", "{type: string}", contract.Schema{Type: model.StringType}},
		{"{$ref: '#/components/schemas/Owner'}", "{}", contract.Schema{Ref: "Owner"}},
		{"{type: integer}", "{type: integer}", contract.Schema{Type: model.IntegerType}},
		{"{type: string, nullable: true}", "{type: string}", contract.Schema{Type: model.StringType}},
	}

	for _, tc := range cases {
		expected := tc.expected
		expected.Optional = true

		subject := subjectOf(t, allOfOf(tc.first, tc.second)+"\nOwner: {type: string}")
		assert.Equal(t, expected, subject.Properties["value"], tc.first+" and "+tc.second)
	}
}

func TestSchemas_AllOfDeclaringAnObjectPropertyTwice_MergesItsPropertiesAndJoinsRequired(t *testing.T) {
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Optional: true, Properties: map[string]contract.Schema{
		"color": {Type: model.EnumType, Members: []string{"brown"}},
		"size":  {Type: model.IntegerType},
		"tail":  {Type: model.BooleanType, Optional: true},
	}}, subjectOf(t, allOfOf(
		"{type: object, required: [color], properties: {color: {type: string}, size: {type: number}}}",
		"{type: object, required: [size], properties: {color: {const: brown}, size: {type: integer}, tail: {type: boolean}}}",
	)).Properties["value"])
}

func TestSchemas_AllOfDeclaringAPropertyWithTypesThatExcludeEachOther_IsRefused(t *testing.T) {
	cases := []struct {
		first, second string
		types         []string
	}{
		{"{type: string}", "{type: integer}", []string{"string", "integer"}},
		{"{type: array, items: {}}", "{properties: {a: {type: string}}}", []string{"array", "object"}},
		{"{enum: [a, b]}", "{enum: [c]}", []string{"enum", "enum"}},
		{"{$ref: '#/components/schemas/Owner'}", "{type: string}", []string{"Owner", "string"}},
	}

	for _, tc := range cases {
		assert.Equal(t, []violation.Violation{{
			ErrorCode: "openapi.allof_conflict",
			Path:      "components;schemas;Subject;allOf",
			Source:    "openapi.yaml",
			Details:   map[string]any{"property": "value", "types": tc.types},
		}}, allOfViolations(t, allOfOf(tc.first, tc.second)+"\nOwner: {type: string}"), tc.first+" and "+tc.second)
	}
}

func TestSchemas_AllOfWithSeveralConflicts_ReportsEachProperty(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "openapi.allof_conflict",
			Path:      "components;schemas;Subject;allOf",
			Source:    "openapi.yaml",
			Details:   map[string]any{"property": "id", "types": []string{"string", "integer"}},
		},
		{
			ErrorCode: "openapi.allof_conflict",
			Path:      "components;schemas;Subject;allOf",
			Source:    "openapi.yaml",
			Details:   map[string]any{"property": "owner.name", "types": []string{"string", "boolean"}},
		},
		{
			ErrorCode: "openapi.allof_conflict",
			Path:      "components;schemas;Subject;allOf",
			Source:    "openapi.yaml",
			Details:   map[string]any{"property": "tags", "types": []string{"array", "object"}},
		},
	}, allOfViolations(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/Base'
    - properties:
        id: {type: integer}
        owner: {properties: {name: {type: boolean}}}
        tags: {properties: {first: {type: string}}}
Base:
  properties:
    id: {type: string}
    owner: {properties: {name: {type: string}}}
    tags: {type: array, items: {type: string}}
`))
}

func TestSchemas_AChildNarrowingItsBase_ConvertsWithoutViolations(t *testing.T) {
	_, response := schemasIn(t, `Subject: {$ref: '#/components/schemas/Dog'}
Pet:
  type: object
  required: [petType, name]
  properties:
    petType: {type: string}
    name: {type: string}
    price: {type: number}
    details:
      type: object
      properties:
        color: {type: string}
Dog:
  allOf:
    - $ref: '#/components/schemas/Pet'
    - properties:
        petType: {const: dog}
        price: {format: double}
        details:
          properties:
            size: {type: integer}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"petType": {Type: model.EnumType, Members: []string{"dog"}},
		"name":    {Type: model.StringType},
		"price":   {Type: model.NumberType, Optional: true},
		"details": {Type: model.ObjectType, Optional: true, Properties: map[string]contract.Schema{
			"color": {Type: model.StringType, Optional: true},
			"size":  {Type: model.IntegerType, Optional: true},
		}},
	}}, response["Dog"])
}
