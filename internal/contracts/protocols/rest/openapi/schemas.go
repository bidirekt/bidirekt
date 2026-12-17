package openapi

import (
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/model"
)

const nullType = "null"

func (this *schema) isNullable() bool {
	return this.Nullable || slices.Contains(this.Type, nullType) || slices.Contains(this.Enum, nil)
}

func (this *schema) isNull() bool {
	return len(this.Type) == 1 && this.Type[0] == nullType
}

func (this *schema) types() []string {
	return slices.DeleteFunc(slices.Clone(this.Type), func(name string) bool { return name == nullType })
}

func (this *schema) alternatives() ([]*schema, string) {
	if len(this.OneOf) > 0 {
		return this.OneOf, "oneOf"
	}

	return this.AnyOf, "anyOf"
}

// toNamedSchema converts the schema a ref names: an intersection of named schemas, a component, or the target of a deep
// pointer.
func (this *conversion) toNamedSchema(name string, direction direction) contract.Schema {
	if pair, isPair := this.pairs[[2]string{direction.namespace, name}]; isPair {
		return this.toPairSchema(pair, direction)
	}

	if pointer, isDeep := this.deepPointers[name]; isDeep {
		return this.toSchema(pointer.written, pointer.location, direction)
	}

	return this.toComponentSchema(name, direction)
}

// toComponentSchema converts a component as its own schema: a base whose children inherit it is a union of them, and in
// a child's own allOf the base is the object it declares.
func (this *conversion) toComponentSchema(name string, direction direction) contract.Schema {
	written := this.document.Components.Schemas[name]
	root := contract.NewResourcePath("")
	location := root.Append("components", "schemas", name)

	if children := this.childrenOf(name); len(children) > 0 {
		return this.toInheritanceUnion(name, written, children, location, direction)
	}

	if written.Ref == "" && len(written.OneOf) == 0 && len(written.AnyOf) == 0 && len(written.AllOf) > 0 {
		converted := this.toAllOf(written, location, direction, true)
		converted.Nullable = converted.Nullable || written.isNullable()

		return converted
	}

	return this.toSchema(written, location, direction)
}

func (this *conversion) toSchema(written *schema, location contract.ResourcePath, direction direction) contract.Schema {
	if written == nil || written.boolean != nil {
		return contract.Schema{Type: model.AnyType}
	}

	var converted contract.Schema

	switch alternatives, _ := written.alternatives(); {
	case written.Ref != "":
		converted = this.toRefSchema(written.Ref, location, direction)
	case len(alternatives) > 0:
		converted = this.toAlternatives(written, location, direction)
	case len(written.AllOf) > 0:
		converted = this.toAllOf(written, location, direction, false)
	case len(written.types()) > 1:
		converted = this.toTypeUnion(written, location, direction)
	default:
		converted = this.toTyped(written, location, direction)
	}

	converted.Nullable = converted.Nullable || written.isNullable()

	return converted
}

// toRefSchema reads a $ref as a ref to the schema it names: a component by its name, a deeper pointer by the pointer.
func (this *conversion) toRefSchema(ref string, location contract.ResourcePath, direction direction) contract.Schema {
	target, targetLocation, found := resolveAs[schema](this, ref, location)
	if !found {
		return contract.Schema{Type: model.AnyType}
	}

	name := toRefName(ref)
	if _, isComponent := toComponentName(ref); !isComponent {
		this.deepPointers[name] = deepPointer{written: target, location: targetLocation}
	}

	this.need(direction, name)

	return contract.Schema{Ref: name}
}

func (this *conversion) toTyped(written *schema, location contract.ResourcePath, direction direction) contract.Schema {
	switch toTypeName(written) {
	case "object":
		return this.toObject(written, location, direction)
	case "array":
		items := this.toSchema(written.Items, location.Append("items"), direction)

		return contract.Schema{Type: model.ArrayType, Items: &items}
	case "string":
		if members, isEnum := toStringEnum(written); isEnum {
			return contract.Schema{Type: model.EnumType, Members: members}
		}

		return contract.Schema{Type: model.StringType}
	case "integer":
		return contract.Schema{Type: model.IntegerType}
	case "boolean":
		return contract.Schema{Type: model.BooleanType}
	case "number":
		if written.Format == "float" || written.Format == "double" {
			return contract.Schema{Type: model.FloatType}
		}

		return contract.Schema{Type: model.NumberType}
	default:
		return toFormatOnly(written.Format)
	}
}

// toTypeName is the one type written, or the type the keywords imply when none is.
func toTypeName(written *schema) string {
	if types := written.types(); len(types) > 0 {
		return types[0]
	}

	switch {
	case written.Properties != nil || written.AdditionalProperties != nil:
		return "object"
	case written.Items != nil:
		return "array"
	}

	return toValuesType(append(slices.Clone(written.Enum), written.Const))
}

// toValuesType is the type every value of an enum or const shares, null left out and an integer among numbers a number;
// values of several types share none.
func toValuesType(values []any) string {
	shared := ""

	for _, value := range values {
		switch name := toValueType(value); {
		case value == nil:
		case shared == "" || name == shared:
			shared = name
		case isNumberType(shared) && isNumberType(name):
			shared = "number"
		default:
			return ""
		}
	}

	return shared
}

func toValueType(value any) string {
	switch typed := value.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case int, int64, uint64:
		return "integer"
	case float64:
		if typed == math.Trunc(typed) {
			return "integer"
		}

		return "number"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	default:
		return ""
	}
}

func isNumberType(name string) bool {
	return name == "integer" || name == "number"
}

// toStringEnum gives the values of an enum or const of strings; null is nullability, not a value.
func toStringEnum(written *schema) ([]string, bool) {
	if text, isText := written.Const.(string); isText {
		return []string{text}, true
	}

	var members []string

	for _, value := range written.Enum {
		switch text := value.(type) {
		case nil:
			continue
		case string:
			members = append(members, text)
		default:
			return nil, false
		}
	}

	return members, len(members) > 0
}

func (this *conversion) toObject(written *schema, location contract.ResourcePath, direction direction) contract.Schema {
	if len(written.Properties) > 0 {
		return this.toMergedObject(written, location, direction)
	}

	additional := written.AdditionalProperties
	switch {
	case additional == nil || additional.boolean != nil && *additional.boolean:
		return contract.Schema{Type: model.MapType, Values: &contract.Schema{Type: model.AnyType}}
	case additional.boolean != nil:
		return contract.Schema{Type: model.ObjectType}
	default:
		values := this.toSchema(additional, location.Append("additionalProperties"), direction)

		return contract.Schema{Type: model.MapType, Values: &values}
	}
}

// toAllOf is what every member allows: members that only annotate are left out, a member left alone is that member
// (except a base in a child's own allOf), object members merge into one object and other members intersect.
func (this *conversion) toAllOf(written *schema, location contract.ResourcePath, direction direction, ownAllOf bool) contract.Schema {
	if len(written.Properties) > 0 || len(written.Required) > 0 {
		return this.toMergedObject(written, location, direction)
	}

	var indexes []int

	for index, member := range written.AllOf {
		if member != nil && !member.isNull() && member.boolean == nil && !member.onlyAnnotates() {
			indexes = append(indexes, index)
		}
	}

	if len(indexes) == 1 && (!ownAllOf || !this.isBaseRef(written.AllOf[indexes[0]])) {
		return this.toSchema(written.AllOf[indexes[0]], location.Append("allOf", strconv.Itoa(indexes[0])), direction)
	}

	operands := make([]operand, 0, len(indexes))
	for _, index := range indexes {
		operands = append(operands, this.toOperand(written.AllOf[index], location.Append("allOf", strconv.Itoa(index)), direction))
	}

	if slices.ContainsFunc(operands, func(member operand) bool {
		return this.toKnownTarget(member, direction).schema.Type == model.ObjectType
	}) {
		return this.toMergedObject(written, location, direction)
	}

	if len(operands) == 0 {
		return contract.Schema{Type: model.AnyType}
	}

	intersection := operands[0]
	for _, member := range operands[1:] {
		intersection = this.toIntersected(this.toIntersection(intersection, member, "", location.Append("allOf"), direction), intersection, member, direction)
	}

	this.needRef(direction, intersection.schema)

	return intersection.schema
}

// onlyAnnotates tells a member that constrains nothing, such as one holding only a description.
func (this *schema) onlyAnnotates() bool {
	return this.Ref == "" && len(this.Type) == 0 && this.Format == "" && this.Properties == nil && len(this.Required) == 0 &&
		this.Items == nil && this.AdditionalProperties == nil && this.Enum == nil && this.Const == nil &&
		len(this.AllOf) == 0 && len(this.OneOf) == 0 && len(this.AnyOf) == 0
}

// The types a format written without a type converts to: it allows anything, and in an intersection it refines a number.
// convertingType is the schema of a ref still being converted, for an intersection to wait for.
const (
	floatFormatType   = "format:float"
	integerFormatType = "format:integer"
	convertingType    = "converting"
)

func toFormatOnly(format string) contract.Schema {
	switch format {
	case "float", "double":
		return contract.Schema{Type: floatFormatType}
	case "int32", "int64":
		return contract.Schema{Type: integerFormatType}
	default:
		return contract.Schema{Type: model.AnyType}
	}
}

func isFormatOnly(schema contract.Schema) bool {
	return schema.Type == floatFormatType || schema.Type == integerFormatType
}

// toOperand is the schema a declaration brings to an intersection: a component $ref stays a ref, declared only once it
// is kept.
func (this *conversion) toOperand(written *schema, location contract.ResourcePath, direction direction) operand {
	if written == nil {
		return operand{schema: this.toSchema(written, location, direction)}
	}

	name, isComponent := toComponentName(written.Ref)
	if !isComponent {
		return operand{schema: this.toSchema(written, location, direction), written: written, location: location}
	}

	if _, _, found := resolveAs[schema](this, written.Ref, location); !found {
		return operand{schema: contract.Schema{Type: model.AnyType}}
	}

	return operand{schema: contract.Schema{Ref: name, Nullable: written.isNullable()}}
}

func (this *conversion) needRef(direction direction, schema contract.Schema) {
	if schema.IsRef() {
		this.need(direction, schema.Ref)
	}
}

// toDeclaredSchema is a schema as it is declared, where a format that refined nothing allows anything and a ref to an
// intersection of refs names what the intersection resolved to.
func (this *conversion) toDeclaredSchema(direction direction, converted contract.Schema) contract.Schema {
	return toEverySchema(converted, func(nested contract.Schema) contract.Schema {
		if isFormatOnly(nested) {
			return contract.Schema{Type: model.AnyType, Optional: nested.Optional, Nullable: nested.Nullable}
		}

		if nested.IsRef() {
			nested.Ref = this.toResolvedRef(direction, nested.Ref)
		}

		return nested
	})
}

// toEverySchema is schema with change applied to it and to every schema nested in it.
func toEverySchema(schema contract.Schema, change func(contract.Schema) contract.Schema) contract.Schema {
	schema = change(schema)
	schema.Items = toEveryPart(schema.Items, change)
	schema.Values = toEveryPart(schema.Values, change)
	schema.Properties = toEverySchemas(schema.Properties, change)
	schema.UnionMembers = toEverySchemas(schema.UnionMembers, change)

	return schema
}

func toEveryPart(part *contract.Schema, change func(contract.Schema) contract.Schema) *contract.Schema {
	if part == nil {
		return nil
	}

	changed := toEverySchema(*part, change)

	return &changed
}

func toEverySchemas(schemas map[string]contract.Schema, change func(contract.Schema) contract.Schema) map[string]contract.Schema {
	if schemas == nil {
		return nil
	}

	changed := make(map[string]contract.Schema, len(schemas))
	for name, schema := range schemas {
		changed[name] = toEverySchema(schema, change)
	}

	return changed
}

func (this *conversion) isBaseRef(member *schema) bool {
	name, isComponent := toComponentName(member.Ref)
	base := this.document.Components.Schemas[name]

	return isComponent && base != nil && base.Discriminator != nil
}

// mergedProperties are the properties and required names of a schema and of every allOf member, before optionality.
type mergedProperties struct {
	properties map[string]operand
	required   map[string]bool
}

// The reader decides: a property the provider does not list in required is optional.
func (this *conversion) toMergedObject(written *schema, location contract.ResourcePath, direction direction) contract.Schema {
	merged := this.toMergedProperties(written, location, direction)
	object := toObjectSchema()

	for _, name := range slices.Sorted(maps.Keys(merged.properties)) {
		property := merged.properties[name].schema
		this.needRef(direction, property)
		property.Optional = !merged.required[name]
		object.Properties[name] = property
	}

	return object
}

func (this *conversion) toMergedProperties(written *schema, location contract.ResourcePath, direction direction) mergedProperties {
	key := conversionKey{namespace: direction.namespace, location: location, merges: true}

	return memoized(this, this.merged, key, func() mergedProperties { return mergedProperties{} }, func() mergedProperties {
		return this.mergeProperties(written, location, direction)
	})
}

// mergeProperties joins the properties of written and of every allOf member, a member's own refs kept as refs; a
// property declared more than once is their intersection, refused at the allOf where they meet.
func (this *conversion) mergeProperties(written *schema, location contract.ResourcePath, direction direction) mergedProperties {
	merged := mergedProperties{properties: map[string]operand{}, required: map[string]bool{}}
	allOfLocation := location.Append("allOf")

	for index, member := range written.AllOf {
		if member == nil || member.isNull() || member.boolean != nil {
			continue
		}

		target, targetLocation := member, allOfLocation.Append(strconv.Itoa(index))
		if member.Ref != "" {
			var found bool
			if target, targetLocation, found = resolveAs[schema](this, member.Ref, targetLocation); !found {
				continue
			}
		}

		inherited := this.toMergedProperties(target, targetLocation, direction)
		for _, name := range slices.Sorted(maps.Keys(inherited.properties)) {
			this.mergeProperty(merged, name, inherited.properties[name], allOfLocation, direction)
		}

		maps.Copy(merged.required, inherited.required)
	}

	for _, name := range slices.Sorted(maps.Keys(written.Properties)) {
		property := written.Properties[name]
		if property != nil && direction.leavesOut(property) {
			continue
		}

		this.mergeProperty(merged, name, this.toOperand(property, location.Append("properties", name), direction), allOfLocation, direction)
	}

	for _, name := range written.Required {
		merged.required[name] = true
	}

	return merged
}

func (this *conversion) mergeProperty(merged mergedProperties, name string, property operand, location contract.ResourcePath, direction direction) {
	if declared, isDeclared := merged.properties[name]; isDeclared {
		property = this.toIntersected(this.toIntersection(declared, property, name, location, direction), declared, property, direction)
	}

	merged.properties[name] = property
}

// toIntersection is what both declarations of a property allow; types that exclude each other are refused at location,
// the first declaration kept.
func (this *conversion) toIntersection(
	declared, converted operand,
	property string,
	location contract.ResourcePath,
	direction direction,
) contract.Schema {
	narrower, intersects := this.toNarrower(declared, converted, property, location, direction)
	if !intersects {
		this.report(allOfConflict(this.source, location, property, []string{toTypeToken(declared.schema), toTypeToken(converted.schema)}))

		return declared.schema
	}

	narrower.Optional = declared.schema.Optional && converted.schema.Optional
	narrower.Nullable = declared.schema.Nullable && converted.schema.Nullable

	return narrower
}

// toNarrower compares a ref by the schema it names, together with the other operand.
func (this *conversion) toNarrower(
	declared, converted operand,
	property string,
	location contract.ResourcePath,
	direction direction,
) (contract.Schema, bool) {
	if declared.schema.IsRef() && declared.schema.Ref == converted.schema.Ref {
		return declared.schema, true
	}

	switch {
	case !declared.schema.IsRef() && !converted.schema.IsRef():
		return this.toNarrowerTarget(declared, converted, property, location, direction)
	case this.toMembers(declared, direction) != nil && this.toMembers(converted, direction) != nil:
		return this.toNamedIntersection(declared, converted, property, location, direction)
	default:
		return this.toUnnamedIntersection(declared, converted, property, location, direction)
	}
}

// toKnownTarget is the schema a ref names, where a ref still being converted allows anything.
func (this *conversion) toKnownTarget(ref operand, direction direction) operand {
	target, isKnown := this.toTarget(ref, direction)
	if !isKnown {
		return operand{schema: contract.Schema{Type: model.AnyType}}
	}

	return target
}

func (this *conversion) toNamedLocation(name string) (*schema, contract.ResourcePath, bool) {
	if pointer, isDeep := this.deepPointers[name]; isDeep {
		return pointer.written, pointer.location, true
	}

	written := this.document.Components.Schemas[name]
	root := contract.NewResourcePath("")

	return written, root.Append("components", "schemas", name), written != nil
}

func isSameSchema(first, second contract.Schema) bool {
	first.Optional, first.Nullable = false, false
	second.Optional, second.Nullable = false, false

	return reflect.DeepEqual(first, second)
}

func (this *conversion) toObjectIntersection(
	declared, converted operand,
	property string,
	location contract.ResourcePath,
	direction direction,
) contract.Schema {
	merged := contract.Schema{
		Type:       model.ObjectType,
		Properties: maps.Clone(declared.schema.Properties),
		Optional:   declared.schema.Optional && converted.schema.Optional,
		Nullable:   declared.schema.Nullable && converted.schema.Nullable,
	}

	if merged.Properties == nil && len(converted.schema.Properties) > 0 {
		merged.Properties = map[string]contract.Schema{}
	}

	for _, name := range slices.Sorted(maps.Keys(converted.schema.Properties)) {
		child := converted.schema.Properties[name]
		if _, isDeclared := merged.Properties[name]; isDeclared {
			child = this.toIntersection(
				this.toChild(declared, propertyStep(name), direction),
				this.toChild(converted, propertyStep(name), direction),
				model.ChildPath(property, model.PropertySegment(name)), location, direction)
		}

		merged.Properties[name] = child
	}

	return merged
}

// refinements are the pairs {wider, narrower} of types where the narrower one refines the wider.
var refinements = [][2]string{
	{model.StringType, model.EnumType},
	{model.NumberType, model.FloatType},
	{model.NumberType, model.IntegerType},
	{model.MapType, model.ObjectType},
}

// toNarrowerTarget is the schema of the two that the other contains, items and values compared the same way, or false
// when neither does.
func (this *conversion) toNarrowerTarget(
	declared, converted operand,
	property string,
	location contract.ResourcePath,
	direction direction,
) (contract.Schema, bool) {
	declaredSchema, convertedSchema := declared.schema, converted.schema

	switch {
	case isFormatOnly(convertedSchema):
		return toRefinedByFormat(declaredSchema, convertedSchema), true
	case isFormatOnly(declaredSchema):
		return toRefinedByFormat(convertedSchema, declaredSchema), true
	case convertedSchema.Type == model.AnyType:
		return declaredSchema, true
	case declaredSchema.Type == model.AnyType:
		return convertedSchema, true
	case declaredSchema.IsObject() && convertedSchema.IsObject():
		return this.toObjectIntersection(declared, converted, property, location, direction), true
	case declaredSchema.Type == model.EnumType && convertedSchema.Type == model.EnumType:
		members := slices.DeleteFunc(slices.Clone(declaredSchema.Members), func(value string) bool { return !slices.Contains(convertedSchema.Members, value) })

		return contract.Schema{Type: model.EnumType, Members: members}, len(members) > 0
	case declaredSchema.IsArray() && convertedSchema.IsArray():
		items := this.toIntersection(this.toChild(declared, itemsStep, direction), this.toChild(converted, itemsStep, direction), model.ChildPath(property, model.ItemsSegment), location, direction)

		return contract.Schema{Type: model.ArrayType, Items: &items}, true
	case declaredSchema.IsMap() && convertedSchema.IsMap():
		values := this.toIntersection(this.toChild(declared, valuesStep, direction), this.toChild(converted, valuesStep, direction), model.ChildPath(property, model.ValuesSegment), location, direction)

		return contract.Schema{Type: model.MapType, Values: &values}, true
	case declaredSchema.Type == convertedSchema.Type:
		return declaredSchema, true
	case slices.Contains(refinements, [2]string{declaredSchema.Type, convertedSchema.Type}):
		return convertedSchema, true
	case slices.Contains(refinements, [2]string{convertedSchema.Type, declaredSchema.Type}):
		return declaredSchema, true
	default:
		return declaredSchema, false
	}
}

// toRefinedByFormat is a number refined by a format written without a type; any other type is left as it is.
func toRefinedByFormat(schema, format contract.Schema) contract.Schema {
	switch {
	case schema.Type == model.NumberType && format.Type == floatFormatType:
		return contract.Schema{Type: model.FloatType}
	case schema.Type == model.NumberType && format.Type == integerFormatType:
		return contract.Schema{Type: model.IntegerType}
	case schema.Type == model.AnyType:
		return format
	default:
		return schema
	}
}

func toObjectSchema() contract.Schema {
	return contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{}}
}

func toTypeToken(converted contract.Schema) string {
	if converted.IsRef() {
		return converted.Ref
	}

	return converted.Type
}
