package graphql

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"

	"github.com/bidirekt/broker/internal/model"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
)

// subgraph is a member of a graph as the composition reads it: its schemas, the kind and named type of each
// coordinate, the interfaces each interface implements, its federation directives, the coordinates its @key field
// sets name, the fields another subgraph takes over with @override, the from of each @override that names no member
// of the graph, the field set each @provides selects and the coordinates they select, its roots, the roots it names
// otherwise while a type of its own takes their default name, and whether it is a Federation 1 subgraph.
type subgraph struct {
	name           string
	label          string
	schemas        model.Schemas
	kinds          map[string]string
	namedTypes     map[string]string
	implements     map[string][]string
	directives     map[string][]graphqlmodel.Directive
	keyFields      map[string]bool
	overridden     map[string]bool
	strayOverrides map[string]string
	provides       map[string]ast.SelectionSet
	provided       map[string]bool
	roots          graphqlmodel.Roots
	usedRoots      []rootType
	federation1    bool
}

func toMemberLabel(contract *model.PersistedContract) string {
	if contract.Version == "" {
		return contract.ParticipantName + " (local candidate)"
	}

	return contract.ParticipantName + " " + contract.Version
}

func toSubgraph(contract *model.PersistedContract) subgraph {
	extension, _ := contract.Extensions[graphqlmodel.Protocol.String()].(graphqlmodel.Extension)
	roots := toRootNames(extension.Roots)

	member := subgraph{
		name:           contract.ParticipantName,
		label:          toMemberLabel(contract),
		schemas:        roots.toSchemas(contract.Schemas[graphqlmodel.Namespace]),
		kinds:          make(map[string]string, len(extension.Types)),
		namedTypes:     make(map[string]string, len(extension.Types)),
		implements:     map[string][]string{},
		directives:     map[string][]graphqlmodel.Directive{},
		keyFields:      map[string]bool{},
		overridden:     map[string]bool{},
		strayOverrides: map[string]string{},
		provides:       map[string]ast.SelectionSet{},
		provided:       map[string]bool{},
		roots:          extension.Roots,
		usedRoots:      toUsedRoots(extension),
		federation1:    extension.Federation1,
	}

	for _, info := range extension.Types {
		coordinate := roots.toCoordinate(info.Coordinate)
		member.kinds[coordinate] = info.Kind
		member.namedTypes[coordinate] = roots.toTypeName(info.NamedType)
	}

	for _, implementation := range extension.Implementations {
		member.implements[implementation.Interface] = append(member.implements[implementation.Interface], implementation.Implements)
	}

	for _, directive := range extension.Directives {
		directive.Coordinate = roots.toCoordinate(directive.Coordinate)
		member.directives[directive.Coordinate] = append(member.directives[directive.Coordinate], directive)

		if directive.Directive == graphqlmodel.KeyDirective {
			selections, _ := parseFieldSet(directive.Fields)
			member.addKeyFields(directive.Coordinate, selections)
		}

		if directive.Directive == graphqlmodel.ProvidesDirective {
			member.provides[directive.Coordinate], _ = parseSelections(directive.Fields)
		}
	}

	for coordinate, selections := range member.provides {
		member.addProvided(member.namedTypes[coordinate], selections)
	}

	// An @interfaceObject is the interface, seen from a subgraph that doesn't know its implementations.
	for typeName := range member.kinds {
		if member.marks(typeName, graphqlmodel.InterfaceObjectDirective) {
			member.kinds[typeName] = graphqlmodel.InterfaceKind
		}
	}

	return member
}

func toUsedRoots(extension graphqlmodel.Extension) []rootType {
	var used []rootType
	for _, root := range rootTypes {
		declared := root.of(extension.Roots)
		typeTakesTheName := slices.ContainsFunc(extension.Types, func(info graphqlmodel.TypeInfo) bool { return info.Coordinate == root.typeName })

		if declared != "" && declared != root.typeName && typeTakesTheName {
			used = append(used, root)
		}
	}

	return used
}

// rootNames maps each root type a subgraph names otherwise to the name the graph gives it, Query or Mutation, so
// the roots of every subgraph join whatever their SDL calls them.
type rootNames map[string]string

func toRootNames(roots graphqlmodel.Roots) rootNames {
	names := rootNames{}
	for _, root := range rootTypes {
		if declared := root.of(roots); declared != "" {
			if _, named := names[declared]; !named {
				names[declared] = root.typeName
			}
		}
	}

	maps.DeleteFunc(names, func(declared, typeName string) bool { return declared == typeName })

	return names
}

// A schema the protocol synthesizes for a root field, "RootQuery:pet:arguments", takes the root's new name too.
func (this rootNames) toTypeName(name string) string {
	typeName, synthesized, isSynthesized := strings.Cut(name, ":")
	renamed, isRoot := this[typeName]
	if !isRoot {
		return name
	}

	if isSynthesized {
		return renamed + ":" + synthesized
	}

	return renamed
}

func (this rootNames) toCoordinate(coordinate string) string {
	typeName, member, isMember := strings.Cut(coordinate, ".")
	if !isMember {
		return this.toTypeName(typeName)
	}

	return this.toTypeName(typeName) + "." + member
}

func (this rootNames) toSchemas(schemas model.Schemas) model.Schemas {
	if len(this) == 0 {
		return schemas
	}

	renamed := make(model.Schemas, len(schemas))
	for name, schema := range schemas {
		fields := make(model.Schema, len(schema))
		for path, field := range schema {
			field.Ref = this.toTypeName(field.Ref)
			field.Arguments = this.toTypeName(field.Arguments)
			fields[path] = field
		}

		renamed[this.toTypeName(name)] = fields
	}

	return renamed
}

func (this subgraph) addKeyFields(typeName string, selections ast.SelectionSet) {
	for _, selection := range selections {
		field := selection.(*ast.Field)
		coordinate := typeName + "." + field.Name
		this.keyFields[coordinate] = true
		this.addKeyFields(this.namedTypes[coordinate], field.SelectionSet)
	}
}

// A field a @provides selects on an interface is provided on each of its implementations too.
func (this subgraph) addProvided(typeName string, selections ast.SelectionSet) {
	for _, selection := range selections {
		switch selection := selection.(type) {
		case *ast.Field:
			coordinate := typeName + "." + selection.Name
			this.provided[coordinate] = true

			for path := range this.schemas[typeName] {
				if model.IsMemberSegment(path) {
					this.provided[model.MemberKey(path)+"."+selection.Name] = true
				}
			}

			this.addProvided(this.namedTypes[coordinate], selection.SelectionSet)
		case *ast.InlineFragment:
			this.addProvided(cmp.Or(selection.TypeCondition, typeName), selection.SelectionSet)
		}
	}
}

// declaresMember tells whether the subgraph declares the type a member of the union, or an implementation of the
// interface.
func (this subgraph) declaresMember(abstract, typeName string) bool {
	_, declares := this.schemas[abstract][model.MemberSegment(typeName)]

	return declares
}

func (this subgraph) marks(coordinate, directive string) bool {
	return slices.ContainsFunc(this.directives[coordinate], func(kept graphqlmodel.Directive) bool {
		return kept.Directive == directive
	})
}

func (this subgraph) definesType(typeName string) bool {
	_, defined := this.schemas[typeName]

	return defined && this.kinds[typeName] != ""
}

func (this subgraph) resolves(coordinate string) bool {
	return this.kinds[coordinate] == graphqlmodel.FieldKind && !this.marks(coordinate, graphqlmodel.ExternalDirective) && !this.overridden[coordinate]
}

// A field counts as @shareable when it says so, when a @key of the subgraph names it, when it is an @external a
// @provides selects, or when the subgraph is a Federation 1 one, whose fields Apollo's upgrade all marks @shareable.
func (this subgraph) shares(coordinate string) bool {
	return this.federation1 || this.marks(coordinate, graphqlmodel.ShareableDirective) || this.keyFields[coordinate] || this.providesExternal(coordinate)
}

// An @external field a @provides selects is resolved by the subgraph on the @provides' paths.
func (this subgraph) providesExternal(coordinate string) bool {
	return this.marks(coordinate, graphqlmodel.ExternalDirective) && this.provided[coordinate] && !this.overridden[coordinate]
}

// typed is the type of a field or an argument: its model fields from the outermost list down to the named type.
type typed struct {
	levels []model.Field
	named  string
}

// The levels of a property are the property and each of its list items: "reviews", "reviews[]", …
func (this subgraph) typedAt(schemaName, property, coordinate string) (typed, bool) {
	levels := levelsAt(this.schemas[schemaName], property)

	return typed{levels: levels, named: this.namedTypes[coordinate]}, len(levels) > 0
}

func levelsAt(schema model.Schema, property string) []model.Field {
	var levels []model.Field
	for path := property; ; path += model.ItemsSegment {
		level, declared := schema[path]
		if !declared {
			return levels
		}

		levels = append(levels, level)
	}
}

func (this typed) sameShape(other typed) bool {
	return this.named == other.named && len(this.levels) == len(other.levels)
}

// String writes the type as GraphQL does: [Review!]!
func (this typed) String() string {
	var written strings.Builder
	for _, level := range this.levels {
		if level.Type == model.ArrayType {
			written.WriteString("[")
		}
	}

	written.WriteString(this.named)

	for index := len(this.levels) - 1; index >= 0; index-- {
		if !this.levels[index].Nullable {
			written.WriteString("!")
		}

		if index > 0 {
			written.WriteString("]")
		}
	}

	return written.String()
}

// propertiesOf names the fields of an object, an input or an interface schema; their list items sit at "name[]",
// and an interface's implementations at "(Dog)".
func propertiesOf(schema model.Schema) []string {
	var properties []string
	for path := range schema {
		if path != "" && !strings.Contains(path, model.ItemsSegment) && !model.IsMemberSegment(path) {
			properties = append(properties, path)
		}
	}

	slices.Sort(properties)

	return properties
}
