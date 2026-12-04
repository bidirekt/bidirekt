package contract_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func schemaDocument(t *testing.T, source string) contract.Document {
	t.Helper()

	var document map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(source), &document))

	return document
}

func TestSchemaFromDocument_Primitive(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: string
description: pet name
`))

	assert.Equal(t, contract.Schema{Type: "string", Description: "pet name"}, schema)
	assert.True(t, schema.IsPrimitive())
	assert.False(t, schema.IsObject())
	assert.False(t, schema.IsArray())
	assert.False(t, schema.IsRef())
}

func TestSchemaFromDocument_EveryPrimitiveType(t *testing.T) {
	for _, primitive := range []string{"string", "integer", "float", "number", "boolean"} {
		t.Run(primitive, func(t *testing.T) {
			schema := contract.SchemaFromDocument(contract.Document{"type": primitive})

			assert.True(t, schema.IsPrimitive())
		})
	}
}

func TestSchemaFromDocument_UnknownTypeIsNothing(t *testing.T) {
	schema := contract.SchemaFromDocument(contract.Document{"type": "auid"})

	assert.Equal(t, contract.Schema{Type: "auid"}, schema)
	assert.False(t, schema.IsPrimitive())
	assert.False(t, schema.IsObject())
	assert.False(t, schema.IsArray())
	assert.False(t, schema.IsRef())
}

func TestSchemaFromDocument_TypeThatIsNotAStringIsIgnored(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: 42
`))

	assert.Equal(t, contract.Schema{}, schema)
}

func TestSchemaFromDocument_ObjectWithProperties(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: object
properties:
  id:
    type: string
  name:
    type: string
    optional: true
`))

	assert.Equal(t, contract.Schema{
		Type: "object",
		Properties: map[string]contract.Schema{
			"id":   {Type: "string"},
			"name": {Type: "string", Optional: true},
		},
	}, schema)
	assert.True(t, schema.IsObject())
	assert.False(t, schema.IsArray())
	assert.False(t, schema.IsPrimitive())
	assert.False(t, schema.IsRef())
}

func TestSchemaFromDocument_PropertiesWithoutTypeIsNotAnObject(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `properties:
  id:
    type: string
`))

	assert.Equal(t, contract.Schema{Properties: map[string]contract.Schema{"id": {Type: "string"}}}, schema)
	assert.False(t, schema.IsObject())
	assert.False(t, schema.IsArray())
}

func TestSchemaFromDocument_PropertyThatIsNotAMappingBecomesAZeroSchema(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: object
properties:
  id: string
`))

	assert.Equal(t, map[string]contract.Schema{"id": {}}, schema.Properties)
}

func TestSchemaFromDocument_PropertiesThatIsNotAMappingIsIgnored(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: object
properties: id
`))

	assert.Equal(t, contract.Schema{Type: "object"}, schema)
}

func TestSchemaFromDocument_ArrayWithItems(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: array
items:
  type: integer
`))

	assert.Equal(t, contract.Schema{Type: "array", Items: &contract.Schema{Type: "integer"}}, schema)
	assert.True(t, schema.IsArray())
	assert.False(t, schema.IsObject())
	assert.False(t, schema.IsPrimitive())
	assert.False(t, schema.IsRef())
}

func TestSchemaFromDocument_ArrayWithEmptyItems(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: array
items: {}
`))

	require.NotNil(t, schema.Items)
	assert.Equal(t, contract.Schema{}, *schema.Items)
	assert.True(t, schema.IsArray())
}

func TestSchemaFromDocument_ArrayWithoutItems(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: array
`))

	assert.Nil(t, schema.Items)
	assert.True(t, schema.IsArray())
}

func TestSchemaFromDocument_ItemsThatIsNotAMappingIsIgnored(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: array
items: string
`))

	assert.Equal(t, contract.Schema{Type: "array"}, schema)
}

func TestSchemaFromDocument_ItemsWithoutTypeIsNotAnArray(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `items:
  type: string
`))

	assert.Equal(t, contract.Schema{Items: &contract.Schema{Type: "string"}}, schema)
	assert.False(t, schema.IsArray())
	assert.False(t, schema.IsObject())
}

func TestSchemaFromDocument_Ref(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `ref: Pet
`))

	assert.Equal(t, contract.Schema{Ref: "Pet"}, schema)
	assert.True(t, schema.IsRef())
	assert.False(t, schema.IsObject())
	assert.False(t, schema.IsArray())
	assert.False(t, schema.IsPrimitive())
}

func TestSchemaFromDocument_RefWithTypeIsNotARef(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, "ref: Pet\ntype: object\n"))

	assert.Equal(t, "Pet", schema.Ref)
	assert.False(t, schema.IsRef())
}

func TestSchemaFromDocument_Optional(t *testing.T) {
	assert.True(t, contract.SchemaFromDocument(contract.Document{"type": "string", "optional": true}).Optional)
	assert.False(t, contract.SchemaFromDocument(contract.Document{"type": "string", "optional": false}).Optional)
	assert.False(t, contract.SchemaFromDocument(contract.Document{"type": "string", "optional": "true"}).Optional)
	assert.False(t, contract.SchemaFromDocument(contract.Document{"type": "string"}).Optional)
}

func TestSchemaFromDocument_NestedRecursion(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: object
properties:
  users:
    type: array
    items:
      type: object
      properties:
        tags:
          type: array
          items:
            ref: Tag
`))

	assert.Equal(t, contract.Schema{
		Type: "object",
		Properties: map[string]contract.Schema{
			"users": {
				Type: "array",
				Items: &contract.Schema{
					Type: "object",
					Properties: map[string]contract.Schema{
						"tags": {
							Type:  "array",
							Items: &contract.Schema{Ref: "Tag"},
						},
					},
				},
			},
		},
	}, schema)
}

func TestSchemaFromDocument_NilOrEmptyDocumentGivesAZeroSchema(t *testing.T) {
	assert.Equal(t, contract.Schema{}, contract.SchemaFromDocument(nil))
	assert.Equal(t, contract.Schema{}, contract.SchemaFromDocument(contract.Document{}))

	zero := contract.SchemaFromDocument(nil)
	assert.False(t, zero.IsObject())
	assert.False(t, zero.IsArray())
	assert.False(t, zero.IsPrimitive())
	assert.False(t, zero.IsRef())
}

func TestSchemaFromDocument_Nullable(t *testing.T) {
	assert.True(t, contract.SchemaFromDocument(contract.Document{"type": "string", "nullable": true}).Nullable)
	assert.False(t, contract.SchemaFromDocument(contract.Document{"type": "string", "nullable": false}).Nullable)
	assert.False(t, contract.SchemaFromDocument(contract.Document{"type": "string", "nullable": "true"}).Nullable)
	assert.False(t, contract.SchemaFromDocument(contract.Document{"type": "string"}).Nullable)
}

func TestSchemaFromDocument_NullableAndOptionalAreIndependent(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: object
properties:
  avatar:
    type: string
    nullable: true
  nickname:
    type: string
    optional: true
  bio:
    type: string
    optional: true
    nullable: true
  manager:
    ref: User
    nullable: true
`))

	assert.Equal(t, contract.Schema{
		Type: "object",
		Properties: map[string]contract.Schema{
			"avatar":   {Type: "string", Nullable: true},
			"nickname": {Type: "string", Optional: true},
			"bio":      {Type: "string", Optional: true, Nullable: true},
			"manager":  {Ref: "User", Nullable: true},
		},
	}, schema)
}

func TestSchemaFromDocument_MapWithValues(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: map
values:
  ref: Pet
  nullable: true
`))

	assert.Equal(t, contract.Schema{Type: "map", Values: &contract.Schema{Ref: "Pet", Nullable: true}}, schema)
	assert.True(t, schema.IsMap())
	assert.False(t, schema.IsObject())
	assert.False(t, schema.IsArray())
	assert.False(t, schema.IsPrimitive())
	assert.False(t, schema.IsRef())
}

func TestSchemaFromDocument_ValuesWithoutTypeIsNotAMap(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `values:
  type: string
`))

	assert.Equal(t, contract.Schema{Values: &contract.Schema{Type: "string"}}, schema)
	assert.False(t, schema.IsMap())
	assert.False(t, schema.IsObject())
	assert.False(t, schema.IsArray())
}

func TestSchemaFromDocument_ValuesThatIsNotAMappingIsIgnored(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: map
values: string
`))

	assert.Equal(t, contract.Schema{Type: "map"}, schema)
}

func TestSchemaChildren_ObjectPropertiesInNameOrder(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: object
properties:
  name: { type: string }
  age: { type: integer }
`))

	assert.Equal(t, []contract.SchemaChild{
		{DocumentPath: "properties;age", Segment: "age", Schema: contract.Schema{Type: "integer"}},
		{DocumentPath: "properties;name", Segment: "name", Schema: contract.Schema{Type: "string"}},
	}, schema.Children())
}

func TestSchemaChildren_ArrayItemsAndMapValues(t *testing.T) {
	array := contract.SchemaFromDocument(schemaDocument(t, "type: array\nitems: { type: string }\n"))
	mapping := contract.SchemaFromDocument(schemaDocument(t, "type: map\nvalues: { ref: Pet }\n"))

	assert.Equal(t, []contract.SchemaChild{
		{DocumentPath: "items", Segment: "[]", Schema: contract.Schema{Type: "string"}},
	}, array.Children())
	assert.Equal(t, []contract.SchemaChild{
		{DocumentPath: "values", Segment: "{}", Schema: contract.Schema{Ref: "Pet"}},
	}, mapping.Children())
}

func TestSchemaChildren_UnionPropertiesThenMembers(t *testing.T) {
	schema := contract.Schema{
		Type:         "union",
		Properties:   map[string]contract.Schema{"name": {Type: "string"}, "id": {Type: "string"}},
		UnionMembers: map[string]contract.Schema{"Person": {Ref: "Person"}, "Org": {Ref: "Org"}},
	}

	assert.Equal(t, []contract.SchemaChild{
		{DocumentPath: "properties;id", Segment: "id", Schema: contract.Schema{Type: "string"}},
		{DocumentPath: "properties;name", Segment: "name", Schema: contract.Schema{Type: "string"}},
		{DocumentPath: "members;Org", Segment: "(Org)", Schema: contract.Schema{Ref: "Org"}},
		{DocumentPath: "members;Person", Segment: "(Person)", Schema: contract.Schema{Ref: "Person"}},
	}, schema.Children())
}

func TestSchemaChildren_NoneForLeavesRefsAndMissingChildren(t *testing.T) {
	for name, source := range map[string]string{
		"primitive":               "type: string\n",
		"ref":                     "ref: Pet\n",
		"array without items":     "type: array\n",
		"map without values":      "type: map\n",
		"properties without type": "properties:\n  name: { type: string }\n",
	} {
		t.Run(name, func(t *testing.T) {
			schema := contract.SchemaFromDocument(schemaDocument(t, source))

			assert.Empty(t, schema.Children())
		})
	}
}

func TestSchemaFromDocument_EnumKeepsItsMembersInTheWrittenOrder(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: enum
members: [sold, available, pending]
`))

	assert.Equal(t, contract.Schema{Type: "enum", Members: []string{"sold", "available", "pending"}}, schema)
	assert.Empty(t, schema.Children())
}

func TestSchemaFromDocument_UnionKeepsEachMemberAsARef(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: union
members:
  pix: { ref: PixPayment }
  card: { ref: CardPayment }
`))

	assert.Equal(t, contract.Schema{Type: "union", UnionMembers: map[string]contract.Schema{
		"card": {Ref: "CardPayment"},
		"pix":  {Ref: "PixPayment"},
	}}, schema)
	assert.Equal(t, []contract.SchemaChild{
		{DocumentPath: "members;card", Segment: "(card)", Schema: contract.Schema{Ref: "CardPayment"}},
		{DocumentPath: "members;pix", Segment: "(pix)", Schema: contract.Schema{Ref: "PixPayment"}},
	}, schema.Children())
}

func TestSchemaFromDocument_ScalarNameAndPropertyArguments(t *testing.T) {
	schema := contract.SchemaFromDocument(schemaDocument(t, `type: object
properties:
  bornAt:
    type: scalar
    name: DateTime
  reviews:
    ref: ReviewList
    arguments: ReviewsArguments
`))

	assert.Equal(t, contract.Schema{
		Type: "object",
		Properties: map[string]contract.Schema{
			"bornAt":  {Type: "scalar", Scalar: "DateTime"},
			"reviews": {Ref: "ReviewList", Arguments: "ReviewsArguments"},
		},
	}, schema)
}
