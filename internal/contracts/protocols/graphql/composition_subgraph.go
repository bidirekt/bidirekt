package graphql

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"

	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

// subgraph is a member of a graph as the composition reads it: its schemas, the kind and named type of each
// coordinate, the interfaces each interface implements, its federation directives, the fields another subgraph takes
// over with @override, the field set each @provides and each @requires selects, the contexts each type sets and the
// ones each field's arguments read, its roots, and the roots it names otherwise while a type of its own takes their
// default name.
type subgraph struct {
	name       string
	label      string
	schemas    model.Schemas
	kinds      map[string]string
	namedTypes map[string]string
	implements map[string][]string
	directives map[string][]graphqlmodel.Directive
	overridden map[string]bool
	provides   map[string]ast.SelectionSet
	requires   map[string]fieldSet
	contexts   map[string][]string
	contextual map[string][]contextRead
	roots      graphqlmodel.Roots
	usedRoots  []rootType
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
		name:       contract.ParticipantName,
		label:      toMemberLabel(contract),
		schemas:    roots.toSchemas(contract.Schemas[graphqlmodel.Namespace]),
		kinds:      make(map[string]string, len(extension.Types)),
		namedTypes: make(map[string]string, len(extension.Types)),
		implements: map[string][]string{},
		directives: map[string][]graphqlmodel.Directive{},
		overridden: map[string]bool{},
		provides:   map[string]ast.SelectionSet{},
		requires:   map[string]fieldSet{},
		contexts:   map[string][]string{},
		contextual: map[string][]contextRead{},
		roots:      extension.Roots,
		usedRoots:  toUsedRoots(extension),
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

		if directive.Directive == graphqlmodel.ProvidesDirective {
			member.provides[directive.Coordinate], _ = parseSelections(directive.Fields)
		}

		if directive.Directive == graphqlmodel.RequiresDirective {
			member.requires[directive.Coordinate] = toRequiredFieldSet(directive.Fields)
		}

		if directive.Directive == graphqlmodel.ContextDirective {
			member.contexts[directive.Coordinate] = append(member.contexts[directive.Coordinate], directive.ContextName)
		}

		if reference := contextReference.FindStringSubmatch(directive.ContextField); directive.Directive == graphqlmodel.FromContextDirective && reference != nil {
			field, _, _ := strings.Cut(directive.Coordinate, "(")
			member.contextual[field] = append(member.contextual[field], contextRead{name: reference[1], field: directive.ContextField, selects: toRequiredFieldSet(unwrapped(reference[2]))})
		}
	}

	// An @interfaceObject is the interface, seen from a subgraph that doesn't know its implementations.
	for typeName := range member.kinds {
		if member.marks(typeName, graphqlmodel.InterfaceObjectDirective) {
			member.kinds[typeName] = graphqlmodel.InterfaceKind
		}
	}

	return member
}

// A @fromContext reads a context by its name, after a $, and selects from the type that sets it: "$userContext { name }".
var contextReference = regexp.MustCompile(`^[\s,]*\$[\s,]*([A-Za-z_]\w*)([\s\S]*)$`)

type contextRead struct {
	name    string
	field   string
	selects fieldSet
}

// fieldSet is what a @requires or a @fromContext selects; one that doesn't parse is never met.
type fieldSet struct {
	selections ast.SelectionSet
	parsed     bool
}

// The selection after the context's name is either wrapped in braces, "{ name }", or a list of inline fragments.
func unwrapped(selection string) string {
	trimmed := strings.TrimSpace(selection)
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		return trimmed[1 : len(trimmed)-1]
	}

	return trimmed
}

func toRequiredFieldSet(raw string) fieldSet {
	selections, parsed := parseSelections(raw)

	return fieldSet{selections: selections, parsed: parsed}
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

func (this subgraph) marks(coordinate, directive string) bool {
	_, marked := this.directiveOf(coordinate, directive)

	return marked
}

func (this subgraph) directiveOf(coordinate, directive string) (graphqlmodel.Directive, bool) {
	index := slices.IndexFunc(this.directives[coordinate], func(kept graphqlmodel.Directive) bool { return kept.Directive == directive })
	if index < 0 {
		return graphqlmodel.Directive{}, false
	}

	return this.directives[coordinate][index], true
}

func (this subgraph) definesType(typeName string) bool {
	_, defined := this.schemas[typeName]

	return defined && this.kinds[typeName] != ""
}

func (this subgraph) resolves(coordinate string) bool {
	return this.kinds[coordinate] == graphqlmodel.FieldKind && !this.marks(coordinate, graphqlmodel.ExternalDirective) && !this.overridden[coordinate]
}

// overrideFromOf names the subgraph a field's @override takes it from; none when the field has no @override.
func (this subgraph) overrideFromOf(coordinate string) string {
	override, _ := this.directiveOf(coordinate, graphqlmodel.OverrideDirective)

	return override.From
}

// typed is the type of a field or an argument: its model fields from the outermost list down to the named type.
type typed struct {
	levels []model.Field
	named  string
}

// The levels of a property are the property and each of its list items: "reviews", "reviews[]", …
func (this subgraph) typedAt(schemaName, property, coordinate string) (typed, bool) {
	schema := this.schemas[schemaName]

	var levels []model.Field
	for path := property; ; path += model.ItemsSegment {
		level, declared := schema[path]
		if !declared {
			break
		}

		levels = append(levels, level)
	}

	return typed{levels: levels, named: this.namedTypes[coordinate]}, len(levels) > 0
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
		if parent, segment, nested := model.ParentOf(path); nested && parent == "" && !model.IsMemberSegment(segment) {
			properties = append(properties, path)
		}
	}

	slices.Sort(properties)

	return properties
}
