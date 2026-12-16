package openapi

import (
	"maps"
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

// toRefSchema reads a $ref to a component as a ref to its name, and a deeper pointer as the schema it points at.
func (this *conversion) toRefSchema(ref string, location contract.ResourcePath, direction direction) contract.Schema {
	target, targetLocation, found := resolveAs[schema](this, ref, location)
	if !found {
		return contract.Schema{Type: model.AnyType}
	}

	if name, isComponent := toComponentName(ref); isComponent {
		this.need(direction, name)

		return contract.Schema{Ref: name}
	}

	if this.inlining[targetLocation] {
		return contract.Schema{Type: model.AnyType}
	}

	this.inlining[targetLocation] = true
	defer delete(this.inlining, targetLocation)

	return this.toSchema(target, targetLocation, direction)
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
		return contract.Schema{Type: model.AnyType}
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

	if _, isEnum := toStringEnum(written); isEnum {
		return "string"
	}

	return ""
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
		object := toObjectSchema()
		required := map[string]bool{}
		this.mergeProperties(&object, required, written, location, location, direction)

		return withOptionality(object, required)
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

// toAllOf merges the members into one object; a member left alone is that member, except a base in a child's own allOf.
func (this *conversion) toAllOf(written *schema, location contract.ResourcePath, direction direction, ownAllOf bool) contract.Schema {
	members := slices.DeleteFunc(slices.Clone(written.AllOf), func(member *schema) bool { return member == nil || member.isNull() })

	keepsAlone := len(members) == 1 && len(written.Properties) == 0 && len(written.Required) == 0
	inheritsBase := ownAllOf && keepsAlone && this.isBaseRef(members[0])
	if keepsAlone && !inheritsBase {
		return this.toSchema(members[0], location.Append("allOf", strconv.Itoa(slices.Index(written.AllOf, members[0]))), direction)
	}

	object := toObjectSchema()
	required := map[string]bool{}
	this.mergeProperties(&object, required, written, location, location.Append("allOf"), direction)

	return withOptionality(object, required)
}

func (this *conversion) isBaseRef(member *schema) bool {
	name, isComponent := toComponentName(member.Ref)
	base := this.document.Components.Schemas[name]

	return isComponent && base != nil && base.Discriminator != nil
}

// mergeProperties copies into object the properties and required names of written and of every allOf member, a member's
// own refs kept as refs; a property declared more than once is their intersection.
func (this *conversion) mergeProperties(
	object *contract.Schema,
	required map[string]bool,
	written *schema,
	location contract.ResourcePath,
	mergeLocation contract.ResourcePath,
	direction direction,
) {
	if this.merging[location] {
		return
	}

	this.merging[location] = true
	defer delete(this.merging, location)

	for index, member := range written.AllOf {
		memberLocation := location.Append("allOf", strconv.Itoa(index))

		if member == nil || member.isNull() || member.boolean != nil {
			continue
		}

		if member.Ref == "" {
			this.mergeProperties(object, required, member, memberLocation, mergeLocation, direction)

			continue
		}

		if target, targetLocation, found := resolveAs[schema](this, member.Ref, memberLocation); found {
			this.mergeProperties(object, required, target, targetLocation, mergeLocation, direction)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(written.Properties)) {
		property := written.Properties[name]
		if property != nil && direction.leavesOut(property) {
			continue
		}

		converted := this.toSchema(property, location.Append("properties", name), direction)

		if declared, isDeclared := object.Properties[name]; isDeclared {
			converted = this.toIntersection(declared, converted, name, mergeLocation)
		}

		object.Properties[name] = converted
	}

	for _, name := range written.Required {
		required[name] = true
	}
}

// toIntersection is what both declarations of a property allow: a refinement keeps the narrower schema and two objects
// merge their properties; types that exclude each other are refused at location, the first declaration kept.
func (this *conversion) toIntersection(declared, converted contract.Schema, property string, location contract.ResourcePath) contract.Schema {
	if declared.IsObject() && converted.IsObject() {
		return this.toObjectIntersection(declared, converted, property, location)
	}

	narrower, intersects := toNarrower(declared, converted)
	if !intersects {
		this.report(allOfConflict(this.source, location, property, []string{toTypeToken(declared), toTypeToken(converted)}))

		return declared
	}

	narrower.Optional = declared.Optional && converted.Optional
	narrower.Nullable = declared.Nullable && converted.Nullable

	return narrower
}

func (this *conversion) toObjectIntersection(declared, converted contract.Schema, property string, location contract.ResourcePath) contract.Schema {
	merged := contract.Schema{
		Type:       model.ObjectType,
		Properties: maps.Clone(declared.Properties),
		Optional:   declared.Optional && converted.Optional,
		Nullable:   declared.Nullable && converted.Nullable,
	}

	if merged.Properties == nil && len(converted.Properties) > 0 {
		merged.Properties = map[string]contract.Schema{}
	}

	for _, name := range slices.Sorted(maps.Keys(converted.Properties)) {
		child := converted.Properties[name]
		if inherited, isDeclared := merged.Properties[name]; isDeclared {
			child = this.toIntersection(inherited, child, model.ChildPath(property, model.PropertySegment(name)), location)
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

// toNarrower is the schema of the two that the other contains, or false when neither does.
func toNarrower(declared, converted contract.Schema) (contract.Schema, bool) {
	switch {
	case converted.Type == model.AnyType:
		return declared, true
	case declared.Type == model.AnyType:
		return converted, true
	case declared.IsRef() || converted.IsRef():
		return declared, declared.Ref == converted.Ref
	case declared.Type == model.EnumType && converted.Type == model.EnumType:
		members := slices.DeleteFunc(slices.Clone(declared.Members), func(value string) bool { return !slices.Contains(converted.Members, value) })

		return contract.Schema{Type: model.EnumType, Members: members}, len(members) > 0
	case declared.Type == converted.Type:
		return declared, true
	}

	switch {
	case slices.Contains(refinements, [2]string{declared.Type, converted.Type}):
		return converted, true
	case slices.Contains(refinements, [2]string{converted.Type, declared.Type}):
		return declared, true
	default:
		return declared, false
	}
}

func toObjectSchema() contract.Schema {
	return contract.Schema{Type: model.ObjectType, Properties: map[string]contract.Schema{}}
}

// The reader decides: a property the provider does not list in required is optional.
func withOptionality(object contract.Schema, required map[string]bool) contract.Schema {
	for name, property := range object.Properties {
		property.Optional = !required[name]
		object.Properties[name] = property
	}

	return object
}

func toTypeToken(converted contract.Schema) string {
	if converted.IsRef() {
		return converted.Ref
	}

	return converted.Type
}
