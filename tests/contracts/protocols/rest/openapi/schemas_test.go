package openapi_test

import (
	"fmt"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/mapper/declarationmapper"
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
		"{enum: [1, 2]}":                          {Type: model.IntegerType},
		"{const: 1}":                              {Type: model.IntegerType},
		"{enum: [1, 2.5]}":                        {Type: model.NumberType},
		"{enum: [true, false]}":                   {Type: model.BooleanType},
		"{enum: [1, null]}":                       {Type: model.IntegerType, Nullable: true},
		"{enum: [{a: 1}]}":                        {Type: model.MapType, Values: anySchema()},
		"{enum: [[1]]}":                           {Type: model.ArrayType, Items: anySchema()},
		"{enum: [a, 1]}":                          {Type: model.AnyType},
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

func TestSchemas_ADeepPointer_IsASchemaNamedAfterThePointer_DeclaredOnceForEveryUse(t *testing.T) {
	request, response := schemasIn(t, `Subject:
  properties:
    owner: {$ref: '#/components/schemas/Pet/properties/owner'}
    keeper: {$ref: '#/components/schemas/Pet/properties/owner'}
Pet:
  properties:
    owner: {type: object, required: [name], properties: {name: {type: string}}}
`)

	assert.Equal(t, map[string]contract.Schema{
		"Subject": {Type: model.ObjectType, Properties: map[string]contract.Schema{
			"owner":  {Ref: "Pet/properties/owner", Optional: true},
			"keeper": {Ref: "Pet/properties/owner", Optional: true},
		}},
		"Pet/properties/owner": {Type: model.ObjectType, Properties: map[string]contract.Schema{"name": {Type: model.StringType}}},
	}, response)
	assert.Equal(t, response, request)
}

func TestSchemas_ADeepPointersName_DecodesItsEscapes(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  properties:
    slash: {$ref: '#/components/schemas/Pet/properties/a~1b'}
    tilde: {$ref: '#/components/schemas/Pet/properties/a~0b'}
    space: {$ref: '#/components/schemas/Pet/properties/first%20name'}
    item: {$ref: '#/components/schemas/Pet/properties/tags/items'}
Pet:
  properties:
    a/b: {type: string}
    a~b: {type: integer}
    first name: {type: boolean}
    tags: {type: array, items: {type: number}}
`)

	assert.Equal(t, contract.Schema{Type: model.StringType}, response["Pet/properties/a/b"])
	assert.Equal(t, contract.Schema{Type: model.IntegerType}, response["Pet/properties/a~b"])
	assert.Equal(t, contract.Schema{Type: model.BooleanType}, response["Pet/properties/first name"])
	assert.Equal(t, contract.Schema{Type: model.NumberType}, response["Pet/properties/tags/items"])
	assert.Equal(t, contract.Schema{Ref: "Pet/properties/a/b", Optional: true}, response["Subject"].Properties["slash"])
	assert.NotContains(t, response, "Pet")
}

func TestSchemas_ADeepPointerIntoDefs_IsASchemaNamedAfterThePointer(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  type: object
  properties:
    tag: {$ref: '#/components/schemas/Pet/$defs/Tag'}
Pet:
  type: object
  $defs:
    Tag: {type: string}
`)

	assert.Equal(t, map[string]contract.Schema{
		"Subject":       {Type: model.ObjectType, Properties: map[string]contract.Schema{"tag": {Ref: "Pet/$defs/Tag", Optional: true}}},
		"Pet/$defs/Tag": {Type: model.StringType},
	}, response)
}

func TestSchemas_ThousandsOfComponents_EachDeclareOnlyTheirOwnProperties_WhileTheGarbageCollectorRuns(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(5))

	const count = 3000

	var document strings.Builder
	document.WriteString("openapi: 3.1.0\npaths:\n")
	for index := range count {
		fmt.Fprintf(&document, "  /c%d:\n    get:\n      responses:\n        \"200\":\n          content:\n            application/json:\n              schema: {$ref: '#/components/schemas/C%d'}\n", index, index)
	}

	document.WriteString("components:\n  schemas:\n")
	for index := range count {
		fmt.Fprintf(&document, "    C%d: {properties: {p%d: {type: string}, q%d: {properties: {r%d: {type: string}}}}}\n", index, index, index, index)
	}

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: document.String()}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)
	require.Len(t, declarations.Schemas, count)

	for _, declaration := range declarations.Schemas {
		index := strings.TrimPrefix(declaration.Name, "C")
		require.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
			"p" + index: {Type: model.StringType, Optional: true},
			"q" + index: {Type: model.ObjectType, Optional: true, Properties: map[string]contract.Schema{"r" + index: {Type: model.StringType, Optional: true}}},
		}}, declaration.Schema, declaration.Name)
	}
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

func TestSchemas_AllOfChainsReachingAComponentTenTimesPerLevel_ConvertEachLevelOnce(t *testing.T) {
	components := "Subject: {$ref: '#/components/schemas/L12'}\nL0: {type: object, required: [id], properties: {id: {type: string}}}\n"
	for level := 1; level <= 12; level++ {
		ref := fmt.Sprintf("{$ref: '#/components/schemas/L%d'}", level-1)
		components += fmt.Sprintf("L%d: {allOf: [%s]}\n", level, strings.TrimSuffix(strings.Repeat(ref+", ", 10), ", "))
	}

	_, response := schemasIn(t, components)

	assert.Equal(t, map[string]contract.Schema{
		"Subject": {Ref: "L12"},
		"L12":     {Type: model.ObjectType, Properties: map[string]contract.Schema{"id": {Type: model.StringType}}},
	}, response)
}

func TestSchemas_ADeepPointerReachedTenTimesPerLevel_IsDeclaredOnce_AndFlattensToRowsLinearInTheDocument(t *testing.T) {
	components := "Subject: {$ref: '#/components/schemas/Levels/properties/l12'}\nLevels:\n  properties:\n    l0: {type: string}\n"
	for level := 1; level <= 12; level++ {
		ref := fmt.Sprintf("{$ref: '#/components/schemas/Levels/properties/l%d'}", level-1)
		properties := ""
		for index := range 10 {
			properties += fmt.Sprintf("p%d: %s, ", index, ref)
		}

		components += fmt.Sprintf("    l%d: {required: [p0], properties: {%s}}\n", level, strings.TrimSuffix(properties, ", "))
	}

	declarations, violations, err := openapi.NewFormat().ToDeclarations(
		[]model.ContractFile{{Source: "openapi.yaml", Content: schemasDocument(components)}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	catalog := protocol.Declarations{Resources: declarations.Resources}
	for _, declaration := range declarations.Schemas {
		catalog.AddSchema(declaration)
	}

	response := catalog.Catalog["openapi_response"]
	assert.Equal(t, contract.Schema{Ref: "Levels/properties/l12"}, response["Subject"])
	assert.Equal(t, contract.Schema{Ref: "Levels/properties/l11"}, response["Levels/properties/l12"].Properties["p0"])
	assert.Equal(t, contract.Schema{Ref: "Levels/properties/l11", Optional: true}, response["Levels/properties/l12"].Properties["p9"])
	assert.Equal(t, contract.Schema{Type: model.StringType}, response["Levels/properties/l0"])
	assert.Len(t, response, 14)

	rows := 0
	for _, schemas := range declarationmapper.ToSchemaModels(catalog) {
		for _, fields := range schemas {
			rows += len(fields)
		}
	}

	assert.Equal(t, 2*(1+12*11+1), rows)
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

func TestSchemas_ARecursiveChainOfAllOfs_ConvertsInLinearTime(t *testing.T) {
	const count = 40

	unguarded, guarded := "Subject: {$ref: '#/components/schemas/S0'}\n", "Subject: {$ref: '#/components/schemas/S0'}\n"
	for index := range count {
		next, afterNext := fmt.Sprintf("{$ref: '#/components/schemas/S%d'}", (index+1)%count), fmt.Sprintf("{$ref: '#/components/schemas/S%d'}", (index+2)%count)
		unguarded += fmt.Sprintf("S%d: {allOf: [%s, %s, {type: object, properties: {p%d: {type: string}}}]}\n", index, next, afterNext, index)
		guarded += fmt.Sprintf("S%d: {type: object, properties: {q%d: {type: string}, p: {allOf: [%s, %s]}}}\n", index, index, next, afterNext)
	}

	_, unguardedSchemas := schemasIn(t, unguarded)
	_, guardedSchemas := schemasIn(t, guarded)

	assert.Contains(t, unguardedSchemas["S0"].Properties, "p0")
	assert.Contains(t, unguardedSchemas["S0"].Properties, "p1")
	assert.Equal(t, contract.Schema{Type: model.StringType, Optional: true}, guardedSchemas["S0"].Properties["q0"])
}

func recursivePairDocument(paths ...string) string {
	document := "openapi: 3.1.0\npaths:\n"
	for _, name := range paths {
		document += fmt.Sprintf("  /%s:\n    get:\n      responses:\n        \"200\":\n          content:\n            application/json:\n              schema: {$ref: '#/components/schemas/%s'}\n", strings.ToLower(name), name)
	}

	return document + `components:
  schemas:
    A:
      type: object
      properties:
        q: {type: string}
        p: {allOf: [{$ref: '#/components/schemas/B'}, {type: object, properties: {z: {type: string}}}]}
    B:
      type: object
      properties:
        r: {type: string}
        p: {allOf: [{$ref: '#/components/schemas/A'}, {type: object, properties: {w: {type: string}}}]}
`
}

func declaredResponseSchema(t *testing.T, content, name string) contract.Schema {
	t.Helper()

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: content}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	for _, declaration := range declarations.Schemas {
		if declaration.Namespace == "openapi_response" && declaration.Name == name {
			return declaration.Schema
		}
	}

	t.Fatalf("no schema %s", name)

	return contract.Schema{}
}

func TestSchemas_AComponentInACycle_IsDeclaredTheSame_WhicheverEndpointReachesTheCycleFirst(t *testing.T) {
	throughA := declaredResponseSchema(t, recursivePairDocument("A", "B"), "B")
	throughB := declaredResponseSchema(t, recursivePairDocument("B"), "B")

	assert.Equal(t, throughA, throughB)
	assert.Equal(t, contract.Schema{Type: model.StringType, Optional: true}, throughB.Properties["r"])
}

func TestSchemas_AllOfOfTwoRecursiveRefs_WhoseIntersectionIsOneOfThem_IsThatRef(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/A'
    - $ref: '#/components/schemas/B'
A: {type: object, properties: {f: {$ref: '#/components/schemas/A'}}}
B: {type: object, properties: {f: {$ref: '#/components/schemas/B'}, g: {type: string}}}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"f": {Ref: "B", Optional: true},
		"g": {Type: model.StringType, Optional: true},
	}}, response["Subject"])
}

func TestSchemas_AllOfOfTwoRecursiveRefs_WhoseIntersectionIsNeither_DeclaresTheIntersectionNamedByItsRefsInByteOrder(t *testing.T) {
	components := `A: {type: object, properties: {f: {$ref: '#/components/schemas/B'}}}
B: {type: object, properties: {f: {$ref: '#/components/schemas/A'}, g: {type: string}}}
`

	for _, written := range [][2]string{{"A", "B"}, {"B", "A"}} {
		_, response := schemasIn(t, fmt.Sprintf("Subject:\n  allOf:\n    - $ref: '#/components/schemas/%s'\n    - $ref: '#/components/schemas/%s'\n", written[0], written[1])+components)

		const name = "A & B"
		intersection := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
			"f": {Ref: name, Optional: true},
			"g": {Type: model.StringType, Optional: true},
		}}
		assert.Equal(t, intersection, response["Subject"], name)
		assert.Equal(t, intersection, response[name], name)
	}
}

func TestSchemas_AllOfOfTwoRefsWhoseIntersectionIsNeither_IsDeclaredOnceNamedByItsRefs_WithoutRecursionToo(t *testing.T) {
	_, response := schemasIn(t, `Subject: {allOf: [{$ref: '#/components/schemas/B'}, {$ref: '#/components/schemas/A'}]}
A: {type: object, properties: {p: {$ref: '#/components/schemas/C'}, q: {$ref: '#/components/schemas/D'}}}
B: {type: object, properties: {p: {$ref: '#/components/schemas/D'}, q: {$ref: '#/components/schemas/C'}}}
C: {type: object, properties: {c: {type: string}}}
D: {type: object, properties: {d: {type: string}}}
`)

	assert.Equal(t, map[string]contract.Schema{
		"Subject": {Type: model.ObjectType, Properties: map[string]contract.Schema{
			"p": {Ref: "C & D", Optional: true},
			"q": {Ref: "C & D", Optional: true},
		}},
		"C & D": {Type: model.ObjectType, Properties: map[string]contract.Schema{
			"c": {Type: model.StringType, Optional: true},
			"d": {Type: model.StringType, Optional: true},
		}},
	}, response)
}

func TestSchemas_AllOfOfTwoChainsOfRefsCrossingThirtyLevels_DeclaresEachPairOnce(t *testing.T) {
	const levels = 30

	crossed := "Subject: {allOf: [{$ref: '#/components/schemas/A0'}, {$ref: '#/components/schemas/B0'}]}\n"
	for level := range levels {
		for _, chain := range [][2]string{{"A", "B"}, {"B", "A"}} {
			crossed += fmt.Sprintf("%s%d: {type: object, properties: {p: {$ref: '#/components/schemas/%s%d'}, q: {$ref: '#/components/schemas/%s%d'}, %s: {type: string}}}\n",
				chain[0], level, chain[0], level+1, chain[1], level+1, strings.ToLower(chain[0]))
		}
	}

	ends := map[string]string{
		"ending":  fmt.Sprintf("A%d: {type: string}\nB%[1]d: {type: string}\n", levels),
		"cycling": fmt.Sprintf("A%d: {type: object, properties: {p: {$ref: '#/components/schemas/A0'}}}\nB%[1]d: {type: object, properties: {p: {$ref: '#/components/schemas/B0'}}}\n", levels),
	}

	for name, end := range ends {
		_, response := schemasIn(t, crossed+end)

		for level := range levels {
			next := contract.Schema{Ref: fmt.Sprintf("A%d & B%d", level+1, level+1), Optional: true}
			intersection := response[fmt.Sprintf("A%d & B%d", level, level)]
			if level == 0 {
				intersection = response["Subject"]
			}

			if level+1 == levels && name == "ending" {
				next = contract.Schema{Ref: fmt.Sprintf("A%d", levels), Optional: true}
			}

			assert.Equal(t, next, intersection.Properties["p"], "%s level %d", name, level)
			assert.Equal(t, next, intersection.Properties["q"], "%s level %d", name, level)
		}

		assert.LessOrEqual(t, len(response), levels+2, name)
	}
}

func TestSchemas_AllOfOfTwoChainsCrossingTwelveLevelsThroughInlineSchemas_DeclaresAPolynomialNumberOfPairs(t *testing.T) {
	const levels = 12

	components := "Subject: {allOf: [{$ref: '#/components/schemas/A0'}, {$ref: '#/components/schemas/B0'}]}\n"
	for level := range levels {
		for _, chain := range [][2]string{{"A", "B"}, {"B", "A"}} {
			same, other := fmt.Sprintf("{$ref: '#/components/schemas/%s%d'}", chain[0], level+1), fmt.Sprintf("{$ref: '#/components/schemas/%s%d'}", chain[1], level+1)
			components += fmt.Sprintf("%s%d: {type: object, properties: {p: {type: object, properties: {p: %s, q: %s}}, q: {allOf: [%s, {type: object, properties: {p: %s}}]}}}\n",
				chain[0], level, same, other, other, same)
		}
	}

	components += fmt.Sprintf("A%d: {type: object, properties: {z: {type: string}}}\nB%[1]d: {type: object, properties: {y: {type: string}}}\n", levels)

	_, response := schemasIn(t, components)

	assert.LessOrEqual(t, len(response), 2*levels*levels)
}

func TestSchemas_AllOfOfComponentsThatAreOnlyARef_IntersectsTheSchemasTheyReach(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/AliasA'
    - $ref: '#/components/schemas/AliasB'
    - {properties: {v: {$ref: '#/components/schemas/AliasNumber'}}}
    - {properties: {v: {$ref: '#/components/schemas/AliasInteger'}}}
AliasA: {$ref: '#/components/schemas/A'}
AliasB: {$ref: '#/components/schemas/B'}
AliasNumber: {$ref: '#/components/schemas/Number'}
AliasInteger: {$ref: '#/components/schemas/Integer'}
A: {type: object, properties: {a: {type: string}}}
B: {type: object, properties: {b: {type: string}}}
Number: {type: number}
Integer: {type: integer}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"a": {Type: model.StringType, Optional: true},
		"b": {Type: model.StringType, Optional: true},
		"v": {Ref: "AliasInteger", Optional: true},
	}}, response["Subject"])
}

func TestSchemas_AllOfsInRecursiveSchemasIntersectingTooManySetsOfSchemas_AreRefusedWhereTheyRunOut(t *testing.T) {
	const levels = 4

	components := "Subject: {allOf: [{$ref: '#/components/schemas/A0'}, {$ref: '#/components/schemas/B0'}]}\n"
	for level := range levels {
		for _, chain := range [][2]string{{"A", "B"}, {"B", "A"}} {
			same, other := fmt.Sprintf("{$ref: '#/components/schemas/%s%d'}", chain[0], level+1), fmt.Sprintf("{$ref: '#/components/schemas/%s%d'}", chain[1], level+1)
			components += fmt.Sprintf("%s%d: {type: object, properties: {p: {type: object, properties: {p: %s, q: %s}}, q: {allOf: [%s, {type: object, properties: {p: %s}}]}}}\n",
				chain[0], level, same, other, other, same)
		}
	}

	components += fmt.Sprintf("A%d: {type: object, properties: {p: {$ref: '#/components/schemas/A0'}}}\nB%[1]d: {type: object, properties: {p: {$ref: '#/components/schemas/B0'}}}\n", levels)

	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.allof_too_complex",
		Path:      "components;schemas;Subject;allOf",
		Source:    "openapi.yaml",
	}}, allOfViolations(t, components))
}

func TestSchemas_AllOfsOfComponentsThatAreEachOthersAllOf_Converts(t *testing.T) {
	_, response := schemasIn(t, `Subject: {$ref: '#/components/schemas/A'}
A:
  allOf:
    - $ref: '#/components/schemas/B'
    - {type: object, properties: {f: {$ref: '#/components/schemas/B'}}}
B:
  allOf:
    - $ref: '#/components/schemas/A'
    - {type: object, properties: {f: {$ref: '#/components/schemas/A'}}}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"f": {Ref: "B", Optional: true}}}, response["A"])
}

func TestSchemas_AllOfOfTwoTreesOfRefsTwelveLevelsDeep_IntersectsEachPairOnce(t *testing.T) {
	components := "Subject: {allOf: [{$ref: '#/components/schemas/L12'}, {$ref: '#/components/schemas/M12'}]}\nL0: {type: string}\nM0: {type: string}\n"
	for level := 1; level <= 12; level++ {
		for _, tree := range []string{"L", "M"} {
			properties := ""
			for index := range 10 {
				properties += fmt.Sprintf("p%d: {$ref: '#/components/schemas/%s%d'}, ", index, tree, level-1)
			}

			components += fmt.Sprintf("%s%d: {type: object, properties: {%s}}\n", tree, level, strings.TrimSuffix(properties, ", "))
		}
	}

	_, response := schemasIn(t, components)

	assert.Len(t, response["Subject"].Properties, 10)
	assert.Equal(t, contract.Schema{Ref: "L11", Optional: true}, response["Subject"].Properties["p9"])
}

func TestSchemas_AllOfOfTwoTreesOfDeepPointersTwelveLevelsDeep_IntersectsEachPairOnce(t *testing.T) {
	components := "Subject: {allOf: [{$ref: '#/components/schemas/L/properties/l12'}, {$ref: '#/components/schemas/M/properties/l12'}]}\n"
	for _, tree := range []string{"L", "M"} {
		components += tree + ":\n  properties:\n    l0: {type: string}\n"
		for level := 1; level <= 12; level++ {
			properties := ""
			for index := range 10 {
				properties += fmt.Sprintf("p%d: {$ref: '#/components/schemas/%s/properties/l%d'}, ", index, tree, level-1)
			}

			components += fmt.Sprintf("    l%d: {type: object, properties: {%s}}\n", level, strings.TrimSuffix(properties, ", "))
		}
	}

	_, response := schemasIn(t, components)

	assert.Len(t, response["Subject"].Properties, 10)
	assert.Equal(t, contract.Schema{Ref: "L/properties/l11", Optional: true}, response["Subject"].Properties["p9"])
}

func TestSchemas_AllOfOfARefAndAnInlineSchemaThatReachEachOther_DeclaresTheIntersectionNamedByTheRefAndThePointer(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/Node'
    - {type: object, properties: {child: {$ref: '#/components/schemas/Node'}}}
Node:
  type: object
  properties:
    child: {type: object, properties: {child: {$ref: '#/components/schemas/Node'}}}
`)

	const name = "Node & Node/properties/child"
	intersection := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"child": {Ref: name, Optional: true}}}
	assert.Equal(t, intersection, response["Subject"])
	assert.Equal(t, intersection, response[name])
}

func TestSchemas_AComponentWhoseNameHoldsASemicolon_NamesAnIntersectionAndIsGroupedInItsCycleByItsWholeName(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/Node;v1'
    - {type: object, properties: {child: {$ref: '#/components/schemas/Node;v1'}}}
Node;v1:
  type: object
  properties:
    child: {type: object, properties: {child: {$ref: '#/components/schemas/Node;v1'}}}
`)

	const name = "Node;v1 & Node;v1/properties/child"
	intersection := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{"child": {Ref: name, Optional: true}}}
	assert.Equal(t, intersection, response["Subject"])
	assert.Equal(t, intersection, response[name])

	cycle := `A;1:
  type: object
  properties:
    q: {type: string}
    p: {allOf: [{$ref: '#/components/schemas/B;1'}, {type: object, properties: {z: {type: string}}}]}
B;1:
  type: object
  properties:
    r: {type: string}
    p: {allOf: [{$ref: '#/components/schemas/A;1'}, {type: object, properties: {w: {type: string}}}]}
`
	_, throughA := schemasIn(t, "Subject: {type: object, properties: {a: {$ref: '#/components/schemas/A;1'}, b: {$ref: '#/components/schemas/B;1'}}}\n"+cycle)
	_, throughB := schemasIn(t, "Subject: {type: object, properties: {b: {$ref: '#/components/schemas/B;1'}, c: {$ref: '#/components/schemas/A;1'}}}\n"+cycle)

	assert.Equal(t, throughA["B;1"], throughB["B;1"])
}

func TestSchemas_AllOfIntersectingARefToTheSchemaBeingConverted_IntersectsTheWholeSchema(t *testing.T) {
	_, response := schemasIn(t, `Subject:
  allOf:
    - {type: object, properties: {p: {$ref: '#/components/schemas/Subject'}}}
    - {type: object, properties: {p: {type: object, properties: {q: {type: string}}}}}
`)

	const name = "Subject & Subject/allOf/1/properties/p"
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"p": {Ref: name, Optional: true},
	}}, response["Subject"])
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"p": {Ref: name, Optional: true},
		"q": {Type: model.StringType, Optional: true},
	}}, response[name])
}

func TestSchemas_ADocumentWithIntersectionsOfRecursiveRefs_ConvertsTheSameEveryTime(t *testing.T) {
	content := schemasDocument(`Subject:
  type: object
  properties:
    a: {$ref: '#/components/schemas/X'}
    b: {$ref: '#/components/schemas/Y'}
P: {type: object, properties: {f: {$ref: '#/components/schemas/P'}, h: {type: integer}}}
Q: {type: object, properties: {f: {$ref: '#/components/schemas/Q'}, g: {type: string}}}
X: {allOf: [{$ref: '#/components/schemas/P'}, {$ref: '#/components/schemas/Q'}]}
Y: {allOf: [{$ref: '#/components/schemas/Q'}, {$ref: '#/components/schemas/P'}]}
`)

	first, _, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: content}}, protocol.Declarations{})
	require.NoError(t, err)

	for range 30 {
		declarations, _, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: content}}, protocol.Declarations{})
		require.NoError(t, err)
		require.Equal(t, first, declarations)
	}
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

func TestSchemas_PropertiesWhoseRefsReachAReadOnlyOrWriteOnlySchema_StayOnTheirSide(t *testing.T) {
	request, response := schemasIn(t, `Subject:
  type: object
  required: [id, password, owner, name]
  properties:
    id: {$ref: '#/components/schemas/Id'}
    password: {$ref: '#/components/schemas/Secret'}
    owner: {$ref: '#/components/schemas/Owner/properties/id'}
    name: {type: string}
Id: {$ref: '#/components/schemas/GeneratedId'}
GeneratedId: {type: integer, readOnly: true}
Secret: {type: string, writeOnly: true}
Owner:
  properties:
    id: {type: string, readOnly: true}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"password": {Ref: "Secret"},
		"name":     {Type: model.StringType},
	}}, request["Subject"])
	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"id":    {Ref: "Id"},
		"owner": {Ref: "Owner/properties/id"},
		"name":  {Type: model.StringType},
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

func TestSchemas_APropertyWithoutValue_IsAny_InAnAllOfMemberToo(t *testing.T) {
	expected := contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"a": {Type: model.AnyType, Optional: true},
		"b": {Type: model.AnyType, Optional: true},
	}}

	assert.Equal(t, expected, subjectOf(t, "Subject:\n  properties:\n    a:\n    b: ~\n"))
	assert.Equal(t, expected, subjectOf(t, "Subject:\n  allOf:\n    - properties:\n        a:\n    - properties: {b: ~}\n"))
}

func allOfViolations(t *testing.T, components string) []violation.Violation {
	t.Helper()

	_, violations, err := openapi.NewFormat().ToDeclarations(
		[]model.ContractFile{{Source: "openapi.yaml", Content: schemasDocument(components)}}, protocol.Declarations{})
	require.NoError(t, err)

	return violations
}

func TestSchemas_ACycleOfSchemasThatAreOnlyRefs_PointsToNothing_AtItsFirstSchema(t *testing.T) {
	cases := map[string]string{
		"refs":             "Subject: {$ref: '#/components/schemas/B'}\nA: {$ref: '#/components/schemas/B'}\nB: {$ref: '#/components/schemas/A'}\n",
		"one-member allOf": "Subject: {$ref: '#/components/schemas/B'}\nA: {allOf: [{$ref: '#/components/schemas/B'}]}\nB: {oneOf: [{$ref: '#/components/schemas/A'}]}\n",
	}

	for name, components := range cases {
		assert.Equal(t, []violation.Violation{{
			ErrorCode: "openapi.ref_unresolved",
			Path:      "components;schemas;A",
			Source:    "openapi.yaml",
			Details:   map[string]any{"ref": "#/components/schemas/B"},
		}}, allOfViolations(t, components), name)
	}

	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.ref_unresolved",
		Path:      "components;schemas;Subject",
		Source:    "openapi.yaml",
		Details:   map[string]any{"ref": "#/components/schemas/Subject"},
	}}, allOfViolations(t, "Subject: {allOf: [{$ref: '#/components/schemas/Subject'}]}\n"))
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
		{"{$ref: '#/components/schemas/Owner'}", "{type: integer}", []string{"Owner", "integer"}},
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
		"price":   {Type: model.FloatType, Optional: true},
		"details": {Type: model.ObjectType, Optional: true, Properties: map[string]contract.Schema{
			"color": {Type: model.StringType, Optional: true},
			"size":  {Type: model.IntegerType, Optional: true},
		}},
	}}, response["Dog"])
}

func TestSchemas_AllOfMembersThatOnlyAnnotate_AreLeftOut(t *testing.T) {
	request, response := schemasIn(t, `Subject:
  allOf:
    - $ref: '#/components/schemas/Status'
    - {description: the status, example: sold, readOnly: true}
Status: {type: string, enum: [available, sold]}
`)

	expected := map[string]contract.Schema{
		"Subject": {Ref: "Status"},
		"Status":  {Type: model.EnumType, Members: []string{"available", "sold"}},
	}
	assert.Equal(t, expected, response)
	assert.Equal(t, expected, request)
	assert.Equal(t, contract.Schema{Type: model.AnyType}, subjectOf(t, "Subject: {allOf: [{description: anything}, {title: Anything}]}"))
}

func TestSchemas_AllOfWithoutObjectMembers_IsTheirIntersection(t *testing.T) {
	cases := map[string]contract.Schema{
		"{allOf: [{type: string}, {format: uuid}]}":                       {Type: model.StringType},
		"{allOf: [{type: string}, {enum: [a, b]}, {description: x}]}":     {Type: model.EnumType, Members: []string{"a", "b"}},
		"{allOf: [{type: number}, {type: integer}, {minimum: 0}]}":        {Type: model.IntegerType},
		"{allOf: [{type: array, items: {}}, {type: array, minItems: 1}]}": {Type: model.ArrayType, Items: anySchema()},
		"{allOf: [{type: string, nullable: true}, {type: string}]}":       {Type: model.StringType},
	}

	for written, expected := range cases {
		assert.Equal(t, expected, subjectOf(t, "Subject: "+written), written)
	}
}

func TestSchemas_AllOfWithoutObjectMembersWhoseTypesExcludeEachOther_IsRefusedOnce(t *testing.T) {
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.allof_conflict",
		Path:      "components;schemas;Subject;allOf",
		Source:    "openapi.yaml",
		Details:   map[string]any{"property": "", "types": []string{"string", "integer"}},
	}}, allOfViolations(t, "Subject: {allOf: [{type: string}, {type: integer}, {type: boolean}]}"))
}

func TestSchemas_AFormatWithoutAType_RefinesANumber_AndLeavesAnyOtherTypeAsItIs(t *testing.T) {
	cases := []struct {
		first, second string
		expected      contract.Schema
	}{
		{"{type: number}", "{format: double}", contract.Schema{Type: model.FloatType}},
		{"{format: float}", "{type: number}", contract.Schema{Type: model.FloatType}},
		{"{type: number}", "{format: int32}", contract.Schema{Type: model.IntegerType}},
		{"{format: int64}", "{type: number}", contract.Schema{Type: model.IntegerType}},
		{"{type: number}", "{format: decimal}", contract.Schema{Type: model.NumberType}},
		{"{type: string}", "{format: double}", contract.Schema{Type: model.StringType}},
		{"{type: integer}", "{format: double}", contract.Schema{Type: model.IntegerType}},
		{"{format: double}", "{}", contract.Schema{Type: model.AnyType}},
		{"{$ref: '#/components/schemas/Amount'}", "{format: double}", contract.Schema{Type: model.FloatType}},
	}

	for _, tc := range cases {
		components := "\nAmount: {type: number}"
		assert.Equal(t, tc.expected, subjectOf(t, "Subject: {allOf: ["+tc.first+", "+tc.second+"]}"+components), "allOf "+tc.first+" and "+tc.second)

		expected := tc.expected
		expected.Optional = true
		assert.Equal(t, expected, subjectOf(t, allOfOf(tc.first, tc.second)+components).Properties["value"], "property "+tc.first+" and "+tc.second)
	}
}

func TestSchemas_AComponentRefInAnAllOf_IsComparedByItsSchema_AndKeptUnlessTheOtherSideIsNarrower(t *testing.T) {
	cases := []struct {
		first, second string
		expected      contract.Schema
	}{
		{"{$ref: '#/components/schemas/AnimalKind'}", "{enum: [cat]}", contract.Schema{Type: model.EnumType, Members: []string{"cat"}}},
		{"{type: string}", "{$ref: '#/components/schemas/AnimalKind'}", contract.Schema{Ref: "AnimalKind"}},
		{"{$ref: '#/components/schemas/AnimalKind'}", "{enum: [dog, cat]}", contract.Schema{Ref: "AnimalKind"}},
		{"{$ref: '#/components/schemas/Name'}", "{type: string}", contract.Schema{Ref: "Name"}},
		{"{$ref: '#/components/schemas/Name'}", "{$ref: '#/components/schemas/AnimalKind'}", contract.Schema{Ref: "AnimalKind"}},
	}

	for _, tc := range cases {
		subject := subjectOf(t, "Subject: {allOf: ["+tc.first+", "+tc.second+"]}\nAnimalKind: {enum: [cat, dog]}\nName: {type: string}")

		assert.Equal(t, tc.expected, subject, tc.first+" and "+tc.second)
	}
}

func TestSchemas_AChildNarrowingAPropertyItsBaseDeclaresByRef_ConvertsWithoutViolations(t *testing.T) {
	_, response := schemasIn(t, `Subject: {$ref: '#/components/schemas/Cat'}
Animal:
  type: object
  required: [kind]
  properties:
    kind: {$ref: '#/components/schemas/AnimalKind'}
AnimalKind: {type: string, enum: [cat, dog]}
Cat:
  allOf:
    - $ref: '#/components/schemas/Animal'
    - properties:
        kind: {enum: [cat]}
`)

	assert.Equal(t, contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{
		"kind": {Type: model.EnumType, Members: []string{"cat"}},
	}}, response["Cat"])
}

func TestSchemas_AllOfDeclaringAnArrayOrAMapTwice_IntersectsItsItemsOrValues(t *testing.T) {
	cases := []struct {
		first, second string
		expected      contract.Schema
	}{
		{"{type: array, items: {type: string}}", "{type: array, items: {enum: [a]}}", contract.Schema{
			Type: model.ArrayType, Items: &contract.Schema{Type: model.EnumType, Members: []string{"a"}},
		}},
		{"{additionalProperties: {type: number}}", "{additionalProperties: {type: integer}}", contract.Schema{
			Type: model.MapType, Values: &contract.Schema{Type: model.IntegerType},
		}},
		{"{type: array, items: {type: array, items: {}}}", "{type: array, items: {type: array, items: {type: boolean}}}", contract.Schema{
			Type: model.ArrayType, Items: &contract.Schema{Type: model.ArrayType, Items: &contract.Schema{Type: model.BooleanType}},
		}},
	}

	for _, tc := range cases {
		expected := tc.expected
		expected.Optional = true

		assert.Equal(t, expected, subjectOf(t, allOfOf(tc.first, tc.second)).Properties["value"], tc.first+" and "+tc.second)
	}
}

func TestSchemas_AFormatWithoutATypeInItemsValuesOrNestedProperties_RefinesANumberThere(t *testing.T) {
	cases := []struct {
		first, second string
		expected      contract.Schema
	}{
		{"{type: array, items: {type: number}}", "{type: array, items: {format: double}}", contract.Schema{
			Type: model.ArrayType, Items: &contract.Schema{Type: model.FloatType},
		}},
		{"{additionalProperties: {format: int64}}", "{additionalProperties: {type: number}}", contract.Schema{
			Type: model.MapType, Values: &contract.Schema{Type: model.IntegerType},
		}},
		{"{properties: {price: {type: number}}}", "{properties: {price: {format: float}}}", contract.Schema{
			Type: model.ObjectType, Properties: map[string]contract.Schema{"price": {Type: model.FloatType, Optional: true}},
		}},
		{"{type: array, items: {format: double}}", "{type: array, items: {}}", contract.Schema{
			Type: model.ArrayType, Items: anySchema(),
		}},
	}

	for _, tc := range cases {
		expected := tc.expected
		expected.Optional = true

		assert.Equal(t, expected, subjectOf(t, allOfOf(tc.first, tc.second)).Properties["value"], tc.first+" and "+tc.second)
	}

	assert.Equal(t, contract.Schema{Type: model.ArrayType, Items: anySchema()}, subjectOf(t, "Subject: {type: array, items: {format: double}}"))
}

func TestSchemas_AllOfDeclaringItemsOrValuesThatExcludeEachOther_IsRefusedOncePerProperty(t *testing.T) {
	cases := []struct {
		first, second, property string
		types                   []string
	}{
		{"{type: array, items: {type: string}}", "{type: array, items: {type: integer}}", "value[]", []string{"string", "integer"}},
		{"{additionalProperties: {type: string}}", "{additionalProperties: {type: boolean}}", "value{}", []string{"string", "boolean"}},
	}

	for _, tc := range cases {
		third := strings.TrimSuffix(allOfOf(tc.first, tc.second), "]}") + ", {properties: {value: " + tc.second + "}}]}"

		assert.Equal(t, []violation.Violation{{
			ErrorCode: "openapi.allof_conflict",
			Path:      "components;schemas;Subject;allOf",
			Source:    "openapi.yaml",
			Details:   map[string]any{"property": tc.property, "types": tc.types},
		}}, allOfViolations(t, third), tc.first+" and "+tc.second)
	}
}

func TestSchemas_AChildInheritingAReadOnlyRequiredProperty_LeavesItOutOfTheRequestOnly(t *testing.T) {
	request, response := schemasIn(t, `Subject: {$ref: '#/components/schemas/Dog'}
Base:
  type: object
  required: [id]
  properties:
    id: {type: integer, readOnly: true}
    name: {type: string}
Dog:
  allOf:
    - $ref: '#/components/schemas/Base'
    - properties:
        bark: {type: boolean}
`)

	assert.Equal(t, map[string]contract.Schema{
		"Subject": {Ref: "Dog"},
		"Dog": {Type: model.ObjectType, Properties: map[string]contract.Schema{
			"name": {Type: model.StringType, Optional: true},
			"bark": {Type: model.BooleanType, Optional: true},
		}},
	}, request)
	assert.Equal(t, map[string]contract.Schema{
		"Subject": {Ref: "Dog"},
		"Dog": {Type: model.ObjectType, Properties: map[string]contract.Schema{
			"id":   {Type: model.IntegerType},
			"name": {Type: model.StringType, Optional: true},
			"bark": {Type: model.BooleanType, Optional: true},
		}},
	}, response)
}
