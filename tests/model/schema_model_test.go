package model_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
)

var schemaPathSpellings = []struct {
	parent, segment, path string
}{
	{"", "city", "city"},
	{"meta", "x", "meta.x"},
	{"", model.ItemsSegment, "[]"},
	{"items", model.ItemsSegment, "items[]"},
	{"items[]", "sku", "items[].sku"},
	{"rows[]", model.ItemsSegment, "rows[][]"},
	{"", model.ValuesSegment, "{}"},
	{"pets", model.ValuesSegment, "pets{}"},
	{"{}", "name", "{}.name"},
	{"tags{}", model.ItemsSegment, "tags{}[]"},
	{"$", "name", "$.name"},
	{"$", model.ItemsSegment, "$[]"},
	{"payment", model.MemberSegment("card"), "payment(card)"},
	{"", model.MemberSegment("card"), "(card)"},
	{"payment(card)", "number", "payment(card).number"},
	{"items[]", model.MemberSegment("pix"), "items[](pix)"},
	{"$.payment", model.MemberSegment("card"), "$.payment(card)"},
	{"Pet", model.PropertySegment("user.name"), `Pet["user.name"]`},
	{"$.owner", model.PropertySegment("first.name"), `$.owner["first.name"]`},
	{"", model.PropertySegment("a(b)"), `["a(b)"]`},
	{`["com.acme.Card"]`, "number", `["com.acme.Card"].number`},
	{`Pet["user.name"]`, model.PropertySegment("x[0]"), `Pet["user.name"]["x[0]"]`},
	{`$["a.b"]`, model.ItemsSegment, `$["a.b"][]`},
	{"Order.payment", model.MemberSegment("card.v2"), `Order.payment("card.v2")`},
	{`Order.payment("card.v2")`, "number", `Order.payment("card.v2").number`},
	{"", model.PropertySegment(`say "hi". \o/`), `["say \"hi\". \\o/"]`},
	{"x", model.MemberSegment(`"q`), `x("q)`},
	{`["x("]`, model.MemberSegment(`q"`), `["x("](q")`},
	{"x", model.PropertySegment(`a"b`), `x.a"b`},
}

func TestChildPath_SpellsPropertiesItemsAndValues(t *testing.T) {
	for _, tc := range schemaPathSpellings {
		assert.Equal(t, tc.path, model.ChildPath(tc.parent, tc.segment), tc.parent+" + "+tc.segment)
	}
}

func TestParentOf_SplitsWhatChildPathJoined(t *testing.T) {
	for _, tc := range schemaPathSpellings {
		parent, segment, nested := model.ParentOf(tc.path)

		assert.True(t, nested, tc.path)
		assert.Equal(t, tc.parent, parent, tc.path)
		assert.Equal(t, tc.segment, segment, tc.path)
	}
}

func TestParentOf_TheSchemaItself_HasNoParent(t *testing.T) {
	_, _, nested := model.ParentOf("")

	assert.False(t, nested)
}

func TestPropertySegment_PlainName_IsTheNameItself(t *testing.T) {
	for _, name := range []string{"city", "first_name", `say "hi"`, `back\slash`, "a;b"} {
		assert.Equal(t, name, model.PropertySegment(name))
	}
}

func TestPropertySegment_NameWithAReservedCharacter_IsQuotedInBrackets(t *testing.T) {
	for _, reserved := range []string{".", "[", "]", "{", "}", "(", ")"} {
		assert.Equal(t, `["a`+reserved+`b"]`, model.PropertySegment("a"+reserved+"b"), reserved)
	}
}

func TestMemberSegment_NameWithAReservedCharacter_IsQuotedInParentheses(t *testing.T) {
	assert.Equal(t, "(card)", model.MemberSegment("card"))
	assert.Equal(t, `("card.v2")`, model.MemberSegment("card.v2"))
	assert.Equal(t, `("a\"b.c\\")`, model.MemberSegment(`a"b.c\`))
}

func TestFieldName_SpellsTheSchemaFollowedByThePathInsideIt(t *testing.T) {
	fieldNames := []struct {
		schema, path, field string
	}{
		{"Order", "", "Order"},
		{"Order", "billing", "Order.billing"},
		{"Order", "items[].sku", "Order.items[].sku"},
		{"Tags", "[]", "Tags[]"},
		{"Pets", "{}.name", "Pets{}.name"},
		{"PriceTables", "[]{}", "PriceTables[]{}"},
		{"Order", "payment(card)", "Order.payment(card)"},
		{"Order", "payment(card).number", "Order.payment(card).number"},
		{"Payment", "(card)", "Payment(card)"},
		{"com.acme.Card", "", `["com.acme.Card"]`},
		{"com.acme.Card", "number", `["com.acme.Card"].number`},
		{"com.acme.Tags", "[]", `["com.acme.Tags"][]`},
		{"Pet", `["user.name"]`, `Pet["user.name"]`},
		{"Order", `payment("card.v2")`, `Order.payment("card.v2")`},
	}

	for _, tc := range fieldNames {
		assert.Equal(t, tc.field, model.FieldName(tc.schema, tc.path), tc.schema+" + "+tc.path)
	}
}

func TestMemberKey_IsTheKeyMemberSegmentWrapped(t *testing.T) {
	for _, key := range []string{"card", "card.v2", `a"b.c\`, `"q"`, `"q`, `q"`} {
		assert.Equal(t, key, model.MemberKey(model.MemberSegment(key)), key)
	}
}

func TestCatalogFor_KeepsOnlyTheNamespacesTheBodiesResolveIn(t *testing.T) {
	yamlSchemas := model.Schemas{"Pet": {"": {Type: "object"}}}
	generatedSchemas := model.Schemas{"EmptyArguments": {"": {Type: "object"}}}
	schemas := map[string]model.Schemas{
		model.YAMLNamespace: yamlSchemas,
		"graphql":           {"Pet": {"": {Type: "object"}}},
		"graphql_generated": generatedSchemas,
	}

	catalog := model.CatalogFor(schemas, []model.ResourceBody{
		{Source: "a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Pet")},
		{Source: "b.yaml"},
		{Source: "c.yaml", Namespace: "graphql_generated", SchemaName: null.StringFrom("EmptyArguments")},
	})

	assert.Equal(t, map[string]model.Schemas{
		model.YAMLNamespace: yamlSchemas,
		"graphql_generated": generatedSchemas,
	}, catalog)
}

func TestIsPrimitiveType_TheFivePrimitives(t *testing.T) {
	assert.Equal(t, []string{"string", "integer", "float", "number", "boolean"}, model.PrimitiveTypes())

	for _, schemaType := range []string{"object", "array", "map", "enum", "union", "scalar", ""} {
		assert.False(t, model.IsPrimitiveType(schemaType), schemaType)
	}
}
