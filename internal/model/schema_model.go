package model

import (
	"slices"
	"strings"
)

// A ref field has no Type: Ref names the schema it points at, which is never copied into it.
// Members holds an enum's values, sorted; a union's members are its child fields at MemberSegment(key), each a ref or a primitive.
// Scalar names a scalar-typed field's scalar; Arguments names the schema of the arguments the field takes.
type Field struct {
	Type      string
	Optional  bool
	Nullable  bool
	Ref       string
	Members   []string
	Scalar    string `json:",omitempty"`
	Arguments string `json:",omitempty"`
}

func (this Field) Equal(other Field) bool {
	return this.Type == other.Type &&
		this.Optional == other.Optional &&
		this.Nullable == other.Nullable &&
		this.Ref == other.Ref &&
		slices.Equal(this.Members, other.Members) &&
		this.Scalar == other.Scalar &&
		this.Arguments == other.Arguments
}

// Schema keys its fields by the path relative to the schema: "" (the schema itself), "city", "meta.x",
// "items[]", "items[].sku", "{}", "{}.name", "payment(card)", `["user.name"]`.
type Schema map[string]Field

const (
	ObjectType  = "object"
	ArrayType   = "array"
	MapType     = "map"
	StringType  = "string"
	IntegerType = "integer"
	FloatType   = "float"
	NumberType  = "number"
	BooleanType = "boolean"
	EnumType    = "enum"
	UnionType   = "union"
	ScalarType  = "scalar"
	AnyType     = "any"
)

func PrimitiveTypes() []string {
	return []string{StringType, IntegerType, FloatType, NumberType, BooleanType}
}

func IsPrimitiveType(schemaType string) bool {
	return slices.Contains(PrimitiveTypes(), schemaType)
}

const (
	ItemsSegment  = "[]"
	ValuesSegment = "{}"
)

// Names holding a reserved character are written quoted, with '"' and '\\' escaped: Pet["user.name"], payment("card.v2").
const reservedCharacters = ".[]{}()"

func PropertySegment(name string) string {
	if !strings.ContainsAny(name, reservedCharacters) {
		return name
	}

	return "[" + quoted(name) + "]"
}

func MemberSegment(key string) string {
	if strings.ContainsAny(key, reservedCharacters) {
		key = quoted(key)
	}

	return "(" + key + ")"
}

func MemberKey(segment string) string {
	return unquoted(strings.TrimSuffix(strings.TrimPrefix(segment, "("), ")"))
}

func IsMemberSegment(segment string) bool {
	return strings.HasPrefix(segment, "(")
}

func quoted(name string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
}

// A plain name never holds a reserved character, so text holding one is a quoted name.
func unquoted(text string) string {
	if !strings.HasPrefix(text, `"`) || !strings.ContainsAny(text, reservedCharacters) {
		return text
	}

	return strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(text[1 : len(text)-1])
}

// The segments the broker writes ("[]", "{}", "(card)", `["user.name"]`) join without a dot.
func startsWithoutDot(path string) bool {
	return strings.HasPrefix(path, "[") || strings.HasPrefix(path, ValuesSegment) || IsMemberSegment(path)
}

func ChildPath(parent, segment string) string {
	switch {
	case startsWithoutDot(segment):
		return parent + segment
	case parent == "":
		return segment
	default:
		return parent + "." + segment
	}
}

func FieldName(schema, path string) string {
	if path == "" {
		return PropertySegment(schema)
	}

	return ChildPath(PropertySegment(schema), path)
}

func ParentOf(path string) (parent string, segment string, nested bool) {
	if path == "" {
		return "", "", false
	}

	parentEnd, segmentStart := 0, 0
	for end := 0; end < len(path); {
		parentEnd, segmentStart = end, end
		if path[end] == '.' {
			segmentStart++
		}

		end = segmentStart + segmentLength(path[segmentStart:])
	}

	return path[:parentEnd], path[segmentStart:], true
}

// segmentLength measures the segment path starts with; a plain name stops at the next segment, which no plain name holds.
func segmentLength(path string) int {
	switch {
	case strings.HasPrefix(path, ItemsSegment), strings.HasPrefix(path, ValuesSegment):
		return 2
	case strings.HasPrefix(path, `["`):
		return closingQuote(path, 2) + 2
	case IsMemberSegment(path):
		return memberSegmentLength(path)
	}

	if length := strings.IndexAny(path, ".[{("); length >= 0 {
		return length
	}

	return len(path)
}

// A plain key may start with '"' too: the segment is quoted only when its quote closes right before ")".
func memberSegmentLength(path string) int {
	if strings.HasPrefix(path, `("`) {
		if closing := closingQuote(path, 2); closing >= 0 && strings.HasPrefix(path[closing:], `")`) {
			return closing + 2
		}
	}

	return strings.Index(path, ")") + 1
}

func closingQuote(path string, from int) int {
	for index := from; index < len(path); index++ {
		switch path[index] {
		case '\\':
			index++
		case '"':
			return index
		}
	}

	return -1
}

type Schemas map[string]Schema

// YAMLNamespace holds the schemas a contract file declares under `schemas:`.
const YAMLNamespace = "yaml"

func CatalogFor(schemas map[string]Schemas, bodies []ResourceBody) map[string]Schemas {
	catalog := map[string]Schemas{}
	for _, body := range bodies {
		if namespaced, declared := schemas[body.Namespace]; declared {
			catalog[body.Namespace] = namespaced
		}
	}

	return catalog
}
