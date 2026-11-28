package graphql

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bidirekt/broker/internal/model"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
)

// implementationsAcross are the objects any subgraph declares implement the interface, the @inaccessible ones too.
func implementationsAcross(interfaceName string, definers []subgraph) []string {
	implementations := map[string]bool{}
	for _, member := range definers {
		for path := range member.schemas[interfaceName] {
			if model.IsMemberSegment(path) {
				implementations[model.MemberKey(path)] = true
			}
		}
	}

	return slices.Sorted(maps.Keys(implementations))
}

// A subgraph that marks an interface @interfaceObject doesn't know its implementations, so it defines none of them.
func (this *composition) checkInterfaceObjectImplementations(interfaceName string, definers []subgraph) {
	implementations := implementationsAcross(interfaceName, definers)

	for _, member := range definers {
		if !member.marks(interfaceName, graphqlmodel.InterfaceObjectDirective) {
			continue
		}

		defined := slices.DeleteFunc(slices.Clone(implementations), func(implementation string) bool { return !member.definesType(implementation) })
		if len(defined) > 0 {
			this.addError(interfaceName, "INTERFACE_OBJECT_USAGE_ERROR", fmt.Sprintf("%s marks %s @interfaceObject, but defines its implementation %s",
				member.label, interfaceName, strings.Join(defined, " and ")), member)
		}
	}
}

// A subgraph whose interface has a resolvable @key resolves any of its entities, so it defines every implementation
// the graph has.
func (this *composition) checkInterfaceKeyImplementations(interfaceName string, definers []subgraph) {
	implementations := implementationsAcross(interfaceName, definers)

	for _, member := range definers {
		resolvable := slices.ContainsFunc(member.directives[interfaceName], func(directive graphqlmodel.Directive) bool {
			return directive.Directive == graphqlmodel.KeyDirective && directive.Resolvable
		})
		if member.marks(interfaceName, graphqlmodel.InterfaceObjectDirective) || !resolvable {
			continue
		}

		missing := slices.DeleteFunc(slices.Clone(implementations), func(implementation string) bool { return member.declaresMember(interfaceName, implementation) })
		if len(missing) > 0 {
			this.addError(interfaceName, "INTERFACE_KEY_MISSING_IMPLEMENTATION_TYPE", fmt.Sprintf("%s has a resolvable @key on %s, but doesn't define its implementation %s",
				member.label, interfaceName, strings.Join(missing, " and ")), member)
		}
	}
}

// checkImplementations checks each type of the graph against the interfaces some subgraph declares it implements: it
// has every field of theirs left in the graph, none of them @inaccessible, each of a type that fits theirs.
func (this *composition) checkImplementations() {
	for _, typeName := range slices.Sorted(maps.Keys(this.kinds)) {
		if kind := this.kinds[typeName]; kind != graphqlmodel.ObjectKind && kind != graphqlmodel.InterfaceKind {
			continue
		}

		for _, interfaceName := range this.interfacesOf(typeName) {
			if this.kinds[interfaceName] != graphqlmodel.InterfaceKind {
				continue
			}

			for _, field := range this.fields[interfaceName] {
				this.checkImplementation(typeName, interfaceName, field)
			}
		}
	}
}

func (this *composition) checkImplementation(typeName, interfaceName, field string) {
	coordinate := typeName + "." + field
	implemented := interfaceName + "." + field

	if this.inaccessible(coordinate) {
		this.refuseInaccessibleImplementation(coordinate, implemented)

		return
	}

	interfaceDeclarers := this.declarersOf(implemented)
	if _, declared := this.schemas[typeName][field]; !declared {
		implementers := slices.DeleteFunc(slices.Clone(this.subgraphs), func(member subgraph) bool {
			return !slices.Contains(member.implements[typeName], interfaceName) && !member.declaresMember(interfaceName, typeName)
		})
		this.addError(coordinate, "INTERFACE_FIELD_NO_IMPLEM", fmt.Sprintf("%s implements %s in %s, but has no field %s, which %s has in %s",
			typeName, interfaceName, joinLabels(implementers), field, interfaceName, joinLabels(interfaceDeclarers)), slices.Concat(implementers, interfaceDeclarers)...)

		return
	}

	for _, argument := range propertiesOf(this.schemas[argumentsSchemaName(interfaceName, field)]) {
		if argumentCoordinate := coordinate + "(" + argument + ":)"; this.inaccessible(argumentCoordinate) {
			this.refuseInaccessibleImplementation(argumentCoordinate, implemented+"("+argument+":)")
		}
	}

	returned := typed{levels: levelsAt(this.schemas[typeName], field), named: this.namedTypes[coordinate]}
	required := typed{levels: levelsAt(this.schemas[interfaceName], field), named: this.namedTypes[implemented]}
	if !returned.same(required) && !this.narrows(returned, required) {
		declarers := slices.Concat(this.declarersOf(coordinate), this.interfaceObjectResolvers[coordinate])
		this.addError(coordinate, "INVALID_GRAPHQL", fmt.Sprintf("%s returns %s in %s, but %s, which it implements, returns %s in %s",
			coordinate, returned, joinLabels(declarers), implemented, required, joinLabels(interfaceDeclarers)), slices.Concat(declarers, interfaceDeclarers)...)
	}
}

func (this *composition) declarersOf(coordinate string) []subgraph {
	return slices.DeleteFunc(slices.Clone(this.subgraphs), func(member subgraph) bool { return member.kinds[coordinate] != graphqlmodel.FieldKind })
}

func (this *composition) refuseInaccessibleImplementation(coordinate, implemented string) {
	markers := slices.DeleteFunc(slices.Clone(this.subgraphs), func(member subgraph) bool { return !member.marks(coordinate, graphqlmodel.InaccessibleDirective) })
	this.addError(coordinate, "IMPLEMENTED_BY_INACCESSIBLE", fmt.Sprintf("%s marks %s @inaccessible, but it implements %s, which is in the graph",
		joinLabels(markers), coordinate, implemented), markers...)
}
