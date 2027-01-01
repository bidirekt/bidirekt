package violationreport_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

func TestToSentence_WritesEveryCoreCode(t *testing.T) {
	reporter := violationreport.NewReporter(nil)

	for _, test := range []struct {
		refused  violation.Violation
		sentence string
	}{
		{
			violation.Violation{ErrorCode: "key.unknown", Path: "provides;rest;/pets;patch", Source: "api.yaml", Details: map[string]any{"key": "patch"}},
			`unknown key «"patch"» at provides rest /pets`,
		},
		{
			violation.Violation{ErrorCode: "value.invalid_kind", Path: "provides;rest;/pets;get", Source: "api.yaml", Details: map[string]any{"expected": "mapping", "got": "string"}},
			`unexpected string at provides rest /pets get, expected mapping`,
		},
		{
			violation.Violation{ErrorCode: "service.name_syntax", Path: "consumes;Payments-API", Source: "api.yaml", Details: map[string]any{"error": "must be snake_case", "key": "Payments-API"}},
			`invalid service name «"Payments-API"» at consumes, must be snake_case`,
		},
		{
			violation.Violation{ErrorCode: "property.name_syntax", Path: "schemas;Pet;properties;user.name", Source: "api.yaml", Details: map[string]any{"error": `must not contain ".", "[", "]", "{", "}" or ";"`, "key": "user.name"}},
			`invalid property name «"user.name"» at schemas Pet properties, must not contain ".", "[", "]", "{", "}" or ";"`,
		},
		{
			violation.Violation{ErrorCode: "schema.name_syntax", Path: "schemas;Pet.v2", Source: "api.yaml", Details: map[string]any{"error": `must not contain ".", "[", "]", "{", "}" or ";"`, "key": "Pet.v2"}},
			`invalid schema name «"Pet.v2"» at schemas, must not contain ".", "[", "]", "{", "}" or ";"`,
		},
		{
			violation.Violation{ErrorCode: "schema.description_syntax", Path: "schemas;Pet;properties;weight;description", Source: "api.yaml", Details: map[string]any{"error": "must be ASCII letters and digits, with single spaces between words", "value": "In kilograms."}},
			`invalid description «"In kilograms."» at schemas Pet properties weight, must be ASCII letters and digits, with single spaces between words`,
		},
		{
			violation.Violation{ErrorCode: "schema.invalid_type", Path: "schemas;Pet;properties;id;type", Source: "api.yaml", Details: map[string]any{"allowed": "object, array, map, string, integer, float, number, boolean", "value": "strng"}},
			`invalid value «"strng"» for «"type"» at schemas Pet properties id, expected one of: object, array, map, string, integer, float, number, boolean`,
		},
		{
			violation.Violation{ErrorCode: "schema.array_without_items", Path: "schemas;Pets", Source: "api.yaml"},
			`array schema without items at schemas Pets`,
		},
		{
			violation.Violation{ErrorCode: "schema.map_without_values", Path: "schemas;Inventory", Source: "api.yaml"},
			`map schema without values at schemas Inventory`,
		},
		{
			violation.Violation{ErrorCode: "schema.object_without_properties", Path: "schemas;Owner;properties;tags", Source: "api.yaml"},
			`object schema without properties at schemas Owner properties tags, declare the keys you read, or use «"type: map"» with «"values"» if the keys vary`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Owner;properties;pets", Source: "api.yaml", Details: map[string]any{"key": "values", "type": "object"}},
			`«"values"» is not allowed on an object schema at schemas Owner properties pets, use it with «"type: map"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Owner;properties;pet", Source: "api.yaml", Details: map[string]any{"key": "type", "type": "ref"}},
			`«"type"» is not allowed beside «"ref"» at schemas Owner properties pet`,
		},
		{
			violation.Violation{ErrorCode: "schema.optional_not_allowed", Path: "schemas;Pet;properties;tags;items", Source: "api.yaml", Details: map[string]any{"position": "items"}},
			`«"optional"» is not allowed on array items at schemas Pet properties tags items, mark the property that holds the array optional, or use «"nullable: true"» for an item that may be null`,
		},
		{
			violation.Violation{ErrorCode: "file.unrecognized", Source: "notes.json", Details: map[string]any{"expected": []string{"openapi: 3.x"}}},
			`not a contract file: expected contract: bidirekt or one of openapi: 3.x`,
		},
		{
			violation.Violation{ErrorCode: "resource.duplicate", Path: "provides;rest;/pets/*;get;responses;200", Source: "store.yaml", Details: map[string]any{"declaredAt": "paths;/pets/{id};get;responses;200", "declaredIn": "api.yaml", "resource": "provides GET /pets/* 200"}},
			`duplicate resource «"provides GET /pets/* 200"» at provides rest /pets/* get responses 200, also declared in api.yaml at paths /pets/{id} get responses 200`,
		},
		{
			violation.Violation{ErrorCode: "resource.type_conflict", Path: "consumes;payments;rest;/invoices;get;responses;200", Source: "b.yaml", Details: map[string]any{"declaredIn": "a.yaml", "declaredType": "string", "property": "$.id", "resource": "consumes payments GET /invoices 200", "type": "integer"}},
			`conflicting type for property «"$.id"» of consumes payments GET /invoices 200: integer here, string in a.yaml`,
		},
		{
			violation.Violation{ErrorCode: "schema.duplicate", Path: "schemas;Pet", Source: "schemas.yaml", Details: map[string]any{"declaredIn": "billing.yaml", "schema": "Pet"}},
			`duplicate schema «"Pet"», also declared in billing.yaml`,
		},
		{
			violation.Violation{ErrorCode: "schema.unresolved_name", Path: "provides;rest;/pets;get;responses;200", Source: "pets.yaml", Details: map[string]any{"resource": "provides GET /pets 200", "schema": "Pets"}},
			`unresolved schema «"Pets"» referenced by provides GET /pets 200`,
		},
		{
			violation.Violation{ErrorCode: "schema.unresolved_ref", Path: "schemas;Invoice;properties;payment", Source: "billing.yaml", Details: map[string]any{"property": "Invoice.payment", "schema": "Payment"}},
			`unresolved ref «"Payment"» in Invoice.payment`,
		},
		{
			violation.Violation{ErrorCode: "schema.ref_cycle", Path: "schemas;A", Source: "api.yaml", Details: map[string]any{"schemas": []string{"A", "B"}}},
			`schema «"A"» only refers to itself through ref (A → B → A): give one of them a type`,
		},
		{
			violation.Violation{ErrorCode: "members.required", Path: "schemas;Pet;properties;status", Source: "api.yaml", Details: map[string]any{"type": "enum"}},
			`«"type: enum"» needs «"members"» at schemas Pet properties status: list its values`,
		},
		{
			violation.Violation{ErrorCode: "members.empty", Path: "schemas;Order;properties;payment;members", Source: "api.yaml", Details: map[string]any{"type": "union"}},
			`«"members"» is empty at schemas Order properties payment: list at least one member`,
		},
		{
			violation.Violation{ErrorCode: "members.duplicate", Path: "schemas;Pet;properties;status;members;2", Source: "api.yaml", Details: map[string]any{"value": "sold"}},
			`value «"sold"» is repeated in «"members"» at schemas Pet properties status`,
		},
		{
			violation.Violation{ErrorCode: "members.not_text", Path: "schemas;Pet;properties;status;members;1", Source: "api.yaml"},
			`each value in «"members"» must be non-empty text at schemas Pet properties status`,
		},
		{
			violation.Violation{ErrorCode: "member.ref_required", Path: "schemas;Order;properties;payment;members;card", Source: "api.yaml", Details: map[string]any{"member": "card"}},
			`member «"card"» needs a «"ref"» to a schema at schemas Order properties payment`,
		},
		{
			violation.Violation{ErrorCode: "member.name_syntax", Path: "schemas;Order;properties;payment;members;card;x", Source: "api.yaml", Details: map[string]any{"error": `must not contain ";" or control characters`, "key": "card;x"}},
			`member key «"card;x"» must not contain ";" or control characters at schemas Order properties payment`,
		},
		{
			violation.Violation{ErrorCode: "member.inline_not_primitive", Path: "schemas;Order;properties;id;members;object", Source: "api.yaml", Details: map[string]any{"member": "object", "type": "object"}},
			`member «"object"» is written inline as object at schemas Order properties id: only string, integer, float, number or boolean can be, use ref`,
		},
		{
			violation.Violation{ErrorCode: "member.key_not_type", Path: "schemas;Order;properties;id;members;text", Source: "api.yaml", Details: map[string]any{"member": "text", "type": "string"}},
			`inline member «"text"» must be named after its type, «"string"» at schemas Order properties id`,
		},
		{
			violation.Violation{ErrorCode: "something.new", Path: "provides;rest;/pets", Source: "api.yaml", Details: map[string]any{"hint": "x"}},
			`something.new at provides rest /pets (hint: x)`,
		},
		{
			violation.Violation{ErrorCode: "schema.array_without_items", Path: "schemas;Pets"},
			`array schema without items at schemas Pets`,
		},
		{
			violation.Violation{ErrorCode: "key.unknown", Path: "version", Source: "api.yaml", Details: map[string]any{"key": "version"}},
			`unknown key «"version"»`,
		},
		{
			violation.Violation{ErrorCode: "service.name_syntax", Path: "consumes;Bad;Svc", Source: "api.yaml", Details: map[string]any{"error": "must be snake_case", "key": "Bad;Svc"}},
			`invalid service name «"Bad;Svc"» at consumes, must be snake_case`,
		},
		{
			violation.Violation{ErrorCode: "property.name_syntax", Path: "schemas;Pet;properties;", Source: "api.yaml", Details: map[string]any{"error": "must not be empty", "key": ""}},
			`invalid property name «""» at schemas Pet properties, must not be empty`,
		},
		{
			violation.Violation{ErrorCode: "property.name_syntax", Path: "schemas;Pet;properties;x;y", Source: "api.yaml", Details: map[string]any{"error": `must not contain ".", "[", "]", "{", "}" or ";"`, "key": "x;y"}},
			`invalid property name «"x;y"» at schemas Pet properties, must not contain ".", "[", "]", "{", "}" or ";"`,
		},
		{
			violation.Violation{ErrorCode: "property.name_syntax", Path: "schemas;Pet;properties;a\u0000b", Source: "api.yaml", Details: map[string]any{"error": "must not contain control characters", "key": "a\u0000b"}},
			`invalid property name «"a\x00b"» at schemas Pet properties, must not contain control characters`,
		},
		{
			violation.Violation{ErrorCode: "schema.name_syntax", Path: "schemas;", Source: "api.yaml", Details: map[string]any{"error": "must not be empty", "key": ""}},
			`invalid schema name «""» at schemas, must not be empty`,
		},
		{
			violation.Violation{ErrorCode: "schema.name_syntax", Path: "schemas;Pet\u0000", Source: "api.yaml", Details: map[string]any{"error": "must not contain control characters", "key": "Pet\u0000"}},
			`invalid schema name «"Pet\x00"» at schemas, must not contain control characters`,
		},
		{
			violation.Violation{ErrorCode: "schema.description_syntax", Path: "schemas;Pet;description", Source: "api.yaml", Details: map[string]any{"error": "must not be empty", "value": ""}},
			`invalid description «""» at schemas Pet, must not be empty`,
		},
		{
			violation.Violation{ErrorCode: "schema.invalid_type", Path: "schemas;Pet;properties;tags;items", Source: "api.yaml", Details: map[string]any{"allowed": "object, array, map, string, integer, float, number, boolean", "value": ""}},
			`missing «"type"» at schemas Pet properties tags items, expected one of: object, array, map, string, integer, float, number, boolean`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Inventory", Source: "api.yaml", Details: map[string]any{"key": "properties", "type": "map"}},
			`«"properties"» is not allowed on a map schema at schemas Inventory, use it with «"type: object"» or «"type: union"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet;properties;name", Source: "api.yaml", Details: map[string]any{"key": "items", "type": "string"}},
			`«"items"» is not allowed on a string schema at schemas Pet properties name, use it with «"type: array"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet;properties;age", Source: "api.yaml", Details: map[string]any{"key": "values", "type": "integer"}},
			`«"values"» is not allowed on an integer schema at schemas Pet properties age, use it with «"type: map"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet;properties;name", Source: "api.yaml", Details: map[string]any{"key": "members", "type": "string"}},
			`«"members"» is not allowed on a string schema at schemas Pet properties name, use it with «"type: enum"» or «"type: union"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Order;properties;payment", Source: "api.yaml", Details: map[string]any{"key": "values", "type": "union"}},
			`«"values"» is not allowed on a union schema at schemas Order properties payment, use it with «"type: map"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Order;properties;payment", Source: "api.yaml", Details: map[string]any{"key": "properties", "type": "union"}},
			`«"properties"» is not allowed on a union schema at schemas Order properties payment, use it with «"type: object"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet;properties;name", Source: "api.yaml", Details: map[string]any{"key": "properties", "type": "string"}},
			`«"properties"» is not allowed on a string schema at schemas Pet properties name, use it with «"type: object"» or «"type: union"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Owner;properties;pet", Source: "api.yaml", Details: map[string]any{"key": "values", "type": "ref"}},
			`«"values"» is not allowed beside «"ref"» at schemas Owner properties pet`,
		},
		{
			violation.Violation{ErrorCode: "schema.optional_not_allowed", Path: "schemas;Pet;properties;scores;values", Source: "api.yaml", Details: map[string]any{"position": "values"}},
			`«"optional"» is not allowed on map values at schemas Pet properties scores values, mark the property that holds the map optional, or use «"nullable: true"» for a value that may be null`,
		},
		{
			violation.Violation{ErrorCode: "schema.optional_not_allowed", Path: "schemas;Pet", Source: "api.yaml", Details: map[string]any{"position": "schema"}},
			`«"optional"» is not allowed on a schema at schemas Pet, mark optional the property that uses it, beside its «"ref"»`,
		},
		{
			violation.Violation{ErrorCode: "schema.optional_not_allowed", Path: "schemas;Pet;properties;owner", Source: "api.yaml", Details: map[string]any{"position": "property"}},
			`schema.optional_not_allowed at schemas Pet properties owner (position: property)`,
		},
		{
			violation.Violation{ErrorCode: "file.unrecognized", Source: "contracts/notes.json", Details: map[string]any{"expected": []string{"openapi: 3.x", "asyncapi: 3.x"}}},
			`not a contract file: expected contract: bidirekt or one of openapi: 3.x, asyncapi: 3.x`,
		},
		{
			violation.Violation{ErrorCode: "resource.duplicate", Path: "paths;/pets/{name};get;responses;200", Source: "api.yaml", Details: map[string]any{"declaredAt": "paths;/pets/{id};get;responses;200", "declaredIn": "api.yaml", "resource": "provides GET /pets/* 200"}},
			`duplicate resource «"provides GET /pets/* 200"», declared at paths /pets/{name} get responses 200 and at paths /pets/{id} get responses 200`,
		},
		{
			violation.Violation{ErrorCode: "resource.duplicate", Path: "paths;/pets/{name};get;responses;200", Source: "api.yaml", Details: map[string]any{"declaredIn": "api.yaml", "resource": "provides GET /pets/* 200"}},
			`duplicate resource «"provides GET /pets/* 200"», declared twice`,
		},
		{
			violation.Violation{ErrorCode: "resource.type_conflict", Path: "consumes;payments;rest;/invoices;get;responses;200", Source: "b.yaml", Details: map[string]any{"declaredIn": "a.yaml", "declaredType": "string", "property": `$.owner["first.name"]`, "resource": "consumes payments GET /invoices 200", "type": "integer"}},
			`conflicting type for property «"$.owner["first.name"]"» of consumes payments GET /invoices 200: integer here, string in a.yaml`,
		},
		{
			violation.Violation{ErrorCode: "resource.type_conflict", Path: "consumes;petstore_api;rest;/pets;get;responses;200", Source: "pets.yaml", Details: map[string]any{"declaredIn": "other.yaml", "declaredType": "enum", "declaredValues": "a, c", "property": "status", "resource": "consumes petstore_api GET /pets 200", "type": "enum", "values": "a, b"}},
			`conflicting values for property «"status"» of consumes petstore_api GET /pets 200: [a, b] here, [a, c] in other.yaml`,
		},
		{
			violation.Violation{ErrorCode: "resource.type_conflict", Path: "consumes;petstore_api;graphql;query;pet;returns", Source: "pets.yaml", Details: map[string]any{"arguments": "ReviewsArgs", "declaredArguments": "FirstReviewsArgs", "declaredIn": "other.yaml", "declaredType": "array", "property": "$.reviews", "resource": "consumes petstore_api query pet", "type": "array"}},
			`conflicting arguments for property «"$.reviews"» of consumes petstore_api query pet: ReviewsArgs here, FirstReviewsArgs in other.yaml`,
		},
		{
			violation.Violation{ErrorCode: "resource.type_conflict", Path: "consumes;petstore_api;graphql;query;pet;returns", Source: "pets.yaml", Details: map[string]any{"arguments": "ReviewsArgs", "declaredArguments": "", "declaredIn": "other.yaml", "declaredType": "array", "property": "$.reviews", "resource": "consumes petstore_api query pet", "type": "array"}},
			`conflicting arguments for property «"$.reviews"» of consumes petstore_api query pet: ReviewsArgs here, none in other.yaml`,
		},
		{
			violation.Violation{ErrorCode: "members.required", Path: "schemas;Order;properties;payment", Source: "api.yaml", Details: map[string]any{"type": "union"}},
			`«"type: union"» needs «"members"» at schemas Order properties payment: map each key to a ref or an inline primitive`,
		},
		{
			violation.Violation{ErrorCode: "members.empty", Path: "schemas;Pet;properties;status;members", Source: "api.yaml", Details: map[string]any{"type": "enum"}},
			`«"members"» is empty at schemas Pet properties status: list at least one value`,
		},
		{
			violation.Violation{ErrorCode: "member.inline_not_primitive", Path: "schemas;Order;properties;id;members;any", Source: "api.yaml", Details: map[string]any{"member": "any", "type": "any"}},
			`member «"any"» is written inline as any at schemas Order properties id: only string, integer, float, number or boolean can be, use ref`,
		},
		{
			violation.Violation{ErrorCode: "member.name_syntax", Path: "schemas;Order;properties;payment;members;a;members;b", Source: "api.yaml", Details: map[string]any{"error": `must not contain ".", "[", "]", "{", "}", ";", "(" or ")"`, "key": "a;members;b"}},
			`member key «"a;members;b"» must not contain ".", "[", "]", "{", "}", ";", "(" or ")" at schemas Order properties payment`,
		},
		{
			violation.Violation{ErrorCode: "schema.duplicate", Path: "schemas;Pet", Source: "schemas.yaml", Details: map[string]any{"declaredIn": "schemas.yaml", "schema": "Pet"}},
			`duplicate schema «"Pet"», declared twice`,
		},
		{
			violation.Violation{ErrorCode: "schema.ref_cycle", Path: "schemas;A", Source: "api.yaml", Details: map[string]any{"schemas": []string{"A", "C", "B"}}},
			`schema «"A"» only refers to itself through ref (A → C → B → A): give one of them a type`,
		},
		{
			violation.Violation{ErrorCode: "schema.ref_cycle", Path: "schemas;Loop", Source: "api.yaml", Details: map[string]any{"schemas": []string{"Loop"}}},
			`schema «"Loop"» only refers to itself through ref (Loop → Loop): give one of them a type`,
		},
		{
			violation.Violation{ErrorCode: "schema.ref_cycle", Path: "schemas;A", Source: "api.yaml"},
			`schema.ref_cycle at schemas A`,
		},
		{
			violation.Violation{ErrorCode: "something.new", Path: "provides;rest;/pets", Source: "api.yaml", Details: map[string]any{"area": "y", "hint": "x"}},
			`something.new at provides rest /pets (area: y, hint: x)`,
		},
		{
			violation.Violation{ErrorCode: "something.new", Path: "provides;rest;/pets", Source: "api.yaml", Details: map[string]any{"area": "y", "hint": "x", "names": []string{"A", "B"}}},
			`something.new at provides rest /pets (area: y, hint: x, names: [A, B])`,
		},
		{
			violation.Violation{ErrorCode: "something.new", Path: "provides;rest;/pets", Source: "api.yaml"},
			`something.new at provides rest /pets`,
		},
		{
			violation.Violation{ErrorCode: "something.new", Source: "api.yaml", Details: map[string]any{"hint": "x"}},
			`something.new (hint: x)`,
		},
		{
			violation.Violation{ErrorCode: "something.new", Source: "api.yaml"},
			`something.new`,
		},
		{
			violation.Violation{ErrorCode: "something.new", Path: "provides;topics;pet_events", Source: "api.yaml", Details: map[string]any{"hint": "x"}},
			`something.new at provides topics pet_events (hint: x)`,
		},
	} {
		t.Run(test.refused.ErrorCode, func(t *testing.T) {
			assert.Equal(t, test.sentence, marked(t, reporter.ToSentence(test.refused)))
		})
	}
}

func TestToSentence_AsksTheProtocols(t *testing.T) {
	reporter := violationreport.NewReporter([]violationreport.ProtocolSentences{topicSentences{}})

	for _, test := range []struct {
		name     string
		refused  violation.Violation
		sentence string
	}{
		{
			"a code a protocol knows gets its sentence",
			violation.Violation{ErrorCode: "topic.name_syntax", Path: "provides;topics;Pet Events", Details: map[string]any{"key": "Pet Events"}},
			`invalid topic name «"Pet Events"»`,
		},
		{
			"a code no protocol knows gets the raw line",
			violation.Violation{ErrorCode: "something.new", Path: "provides;topics;pet_events", Details: map[string]any{"hint": "x"}},
			`something.new at provides topics pet_events (hint: x)`,
		},
		{
			"a key only a protocol declares is used with its type",
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;PetEvent", Details: map[string]any{"key": "partitions", "type": "object"}},
			`«"partitions"» is not allowed on an object schema at schemas PetEvent, use it with «"type: topic"»`,
		},
		{
			"a key the core also declares names the core types first",
			violation.Violation{ErrorCode: "schema.key_not_allowed", Path: "schemas;Pet;properties;name", Details: map[string]any{"key": "members", "type": "string"}},
			`«"members"» is not allowed on a string schema at schemas Pet properties name, use it with «"type: enum"» or «"type: union"» or «"type: topic"»`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.sentence, marked(t, reporter.ToSentence(test.refused)))
		})
	}
}

func TestToSentence_AKeyOfAMissingProtocol_GetsTheRawLine(t *testing.T) {
	sentence := violationreport.NewReporter(nil).ToSentence(violation.Violation{
		ErrorCode: "schema.key_not_allowed", Path: "schemas;PetEvent", Details: map[string]any{"key": "partitions", "type": "object"},
	})

	assert.Equal(t, `schema.key_not_allowed at schemas PetEvent (key: partitions, type: object)`, marked(t, sentence))
}

type topicSentences struct{}

func (this topicSentences) ToSentence(refused violation.Violation) (sentence breakreport.Phrase, known bool) {
	if refused.ErrorCode != "topic.name_syntax" {
		return nil, false
	}

	return violationreport.Sentence(breakreport.Plain("invalid topic name "), violationreport.Escaped(violationreport.Detail(refused, "key"))), true
}

func (this topicSentences) SchemaKeys() map[string][]breakreport.Phrase {
	topic := breakreport.Phrase{violationreport.Quoted("type: topic")}

	return map[string][]breakreport.Phrase{"partitions": {topic}, "members": {topic}}
}

// marked writes a code segment between « and »; the rest of the sentence is plain.
func marked(t *testing.T, sentence breakreport.Phrase) string {
	t.Helper()

	var text strings.Builder
	for _, segment := range sentence {
		require.False(t, segment.IsName())

		if segment.IsCode() {
			text.WriteString("«" + segment.Text + "»")
		} else {
			text.WriteString(segment.Text)
		}
	}

	return text.String()
}
