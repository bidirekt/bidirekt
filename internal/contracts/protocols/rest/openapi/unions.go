package openapi

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/model"
)

// member is one alternative of a union; name is empty when the document gives no hint, and it is then named by position.
type member struct {
	position int
	name     string
	schema   contract.Schema
}

// child is a component that inherits a base: key is its member name in the base's union.
type child struct {
	key       string
	component string
}

func (this *conversion) toAlternatives(written *schema, location contract.ResourcePath, direction direction) contract.Schema {
	alternatives, keyword := written.alternatives()
	mapped := this.toMappedMembers(written.Discriminator, location.Append("discriminator", "mapping"))

	nullable := false
	members := make([]member, 0, len(alternatives))

	for index, alternative := range alternatives {
		if alternative == nil {
			continue
		}

		if alternative.isNull() {
			nullable = true

			continue
		}

		converted := this.toSchema(alternative, location.Append(keyword, strconv.Itoa(index)), direction)
		members = append(members, member{position: index + 1, name: toMemberName(alternative, converted, written.Discriminator, mapped), schema: converted})
	}

	object := toObjectSchema()
	required := map[string]bool{}
	this.mergeProperties(&object, required, written, location, location.Append("allOf"), direction)

	union := toUnion(withDistinctNames(members), withOptionality(object, required).Properties)
	union.Nullable = union.Nullable || nullable

	return union
}

// toTypeUnion reads a list of types as a union of one member per type.
func (this *conversion) toTypeUnion(written *schema, location contract.ResourcePath, direction direction) contract.Schema {
	var members []member

	for index, name := range written.Type {
		if name == nullType {
			continue
		}

		single := *written
		single.Type = typeList{name}

		converted := this.toTyped(&single, location, direction)
		members = append(members, member{position: index + 1, name: toPrimitiveName(converted), schema: converted})
	}

	return toUnion(withDistinctNames(members), nil)
}

// toUnion is the members' union, or the one member when no other member nor property is left.
func toUnion(members map[string]contract.Schema, properties map[string]contract.Schema) contract.Schema {
	if len(properties) == 0 {
		switch len(members) {
		case 0:
			return contract.Schema{Type: model.AnyType}
		case 1:
			for _, only := range members {
				return only
			}
		}

		properties = nil
	}

	return contract.Schema{Type: model.UnionType, UnionMembers: members, Properties: properties}
}

// toMemberName follows the hints in order: the discriminator mapping, the discriminator value of an inline member, the
// component name, the title of an inline member, the type of a primitive member.
func toMemberName(alternative *schema, converted contract.Schema, discriminator *discriminator, mapped map[string]string) string {
	component, isComponent := toComponentName(alternative.Ref)
	if key, isMapped := mapped[component]; isComponent && isMapped {
		return key
	}

	if value, declared := toDiscriminatorValue(alternative, discriminator); declared {
		return value
	}

	if isComponent {
		return component
	}

	if alternative.Ref == "" && alternative.Title != "" {
		return alternative.Title
	}

	return toPrimitiveName(converted)
}

func toPrimitiveName(converted contract.Schema) string {
	if converted.IsPrimitive() {
		return converted.Type
	}

	return ""
}

func toDiscriminatorValue(alternative *schema, discriminator *discriminator) (string, bool) {
	if discriminator == nil || alternative.Ref != "" {
		return "", false
	}

	property := alternative.Properties[discriminator.PropertyName]
	if property == nil {
		return "", false
	}

	if value, isText := property.Const.(string); isText {
		return value, true
	}

	if len(property.Enum) == 1 {
		value, isText := property.Enum[0].(string)

		return value, isText
	}

	return "", false
}

// withDistinctNames keeps one of identical primitive members; members that share any other name, or have none, are named
// by their position.
func withDistinctNames(members []member) map[string]contract.Schema {
	sharing := map[string][]member{}
	for _, candidate := range members {
		sharing[candidate.name] = append(sharing[candidate.name], candidate)
	}

	named := make(map[string]contract.Schema, len(members))

	for _, candidate := range members {
		name := candidate.name
		shared := sharing[name]

		switch {
		case name == "":
			name = strconv.Itoa(candidate.position)
		case len(shared) > 1 && areIdenticalPrimitives(shared):
			if shared[0].position != candidate.position {
				continue
			}
		case len(shared) > 1:
			name = strconv.Itoa(candidate.position)
		}

		named[name] = candidate.schema
	}

	return named
}

func areIdenticalPrimitives(members []member) bool {
	return !slices.ContainsFunc(members, func(candidate member) bool {
		return !candidate.schema.IsPrimitive() ||
			candidate.schema.Type != members[0].schema.Type ||
			candidate.schema.Nullable != members[0].schema.Nullable
	})
}

// toMappedMembers maps each component the discriminator mapping names to its first key in byte order.
func (this *conversion) toMappedMembers(discriminator *discriminator, location contract.ResourcePath) map[string]string {
	if discriminator == nil {
		return nil
	}

	mapped := map[string]string{}

	for _, key := range slices.Sorted(maps.Keys(discriminator.Mapping)) {
		component, found := this.toMappedComponent(discriminator.Mapping[key], location.Append(key))
		if _, taken := mapped[component]; found && !taken {
			mapped[component] = key
		}
	}

	return mapped
}

// toMappedComponent reads a mapping value, a schema name or a $ref, as the component it names.
func (this *conversion) toMappedComponent(value string, location contract.ResourcePath) (string, bool) {
	if !strings.ContainsAny(value, "#/") {
		if this.document.Components.Schemas[value] == nil {
			this.report(refUnresolved(this.source, location, value))

			return "", false
		}

		return value, true
	}

	if _, _, found := resolveAs[schema](this, value, location); !found {
		return "", false
	}

	return toComponentName(value)
}

func (this *conversion) childrenOf(base string) []child {
	if children, known := this.children[base]; known {
		return children
	}

	children := this.toChildren(base)
	this.children[base] = children

	return children
}

// toChildren are the components the base's mapping names, else every component whose allOf refers to the base.
func (this *conversion) toChildren(base string) []child {
	written := this.document.Components.Schemas[base]
	if written == nil || written.Discriminator == nil || len(written.OneOf) > 0 || len(written.AnyOf) > 0 {
		return nil
	}

	var children []child

	if mapping := written.Discriminator.Mapping; len(mapping) > 0 {
		root := contract.NewResourcePath("")
		location := root.Append("components", "schemas", base, "discriminator", "mapping")

		for _, key := range slices.Sorted(maps.Keys(mapping)) {
			if component, found := this.toMappedComponent(mapping[key], location.Append(key)); found {
				children = append(children, child{key: key, component: component})
			}
		}

		return children
	}

	for _, name := range slices.Sorted(maps.Keys(this.document.Components.Schemas)) {
		candidate := this.document.Components.Schemas[name]
		if name != base && candidate != nil && slices.ContainsFunc(candidate.AllOf, refersTo(base)) {
			children = append(children, child{key: name, component: name})
		}
	}

	return children
}

func refersTo(base string) func(*schema) bool {
	return func(member *schema) bool {
		if member == nil {
			return false
		}

		name, isComponent := toComponentName(member.Ref)

		return isComponent && name == base
	}
}

// toInheritanceUnion reads a base as the union of its children, each the base merged with the child; answered, the union
// declares the base's properties, so a reader of the base as an object reads them.
func (this *conversion) toInheritanceUnion(base string, written *schema, children []child, location contract.ResourcePath, direction direction) contract.Schema {
	object := toObjectSchema()
	required := map[string]bool{}
	this.mergeProperties(&object, required, written, location, location.Append("allOf"), direction)
	object = withOptionality(object, required)

	members := make(map[string]contract.Schema, len(children))
	for _, inheriting := range children {
		if inheriting.component == base {
			members[inheriting.key] = object

			continue
		}

		this.need(direction, inheriting.component)
		members[inheriting.key] = contract.Schema{Ref: inheriting.component}
	}

	union := contract.Schema{Type: model.UnionType, UnionMembers: members, Nullable: written.isNullable()}
	if direction.declaresBaseProperties && len(object.Properties) > 0 {
		union.Properties = object.Properties
	}

	return union
}
