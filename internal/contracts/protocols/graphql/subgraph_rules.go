package graphql

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"

	"github.com/bidirekt/broker/internal/contracts/violation"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
)

const (
	keyFieldSet      = "KEY"
	providesFieldSet = "PROVIDES"
)

// A directive merged into the graph can't sit on a field the subgraph doesn't resolve.
var mergedDirectives = []string{"@deprecated", "@specifiedBy", "@" + graphqlmodel.InaccessibleDirective, "@tag"}

var contextReference = regexp.MustCompile(`^[\s,]*\$[\s,]*([A-Za-z_]\w*)([\s\S]*)$`)

// subgraphRules are the rules Apollo checks in each subgraph alone. They refuse the SDL as it is published: each
// refusal is a violation at the coordinate of the element that breaks the rule, its code the Apollo code of the rule
// under federation. (KEY_INVALID_FIELDS is federation.key_invalid_fields). A Federation 1 subgraph is checked for
// its @key field sets only: Apollo's upgrade to Federation 2 removes what the other rules refuse.
type subgraphRules struct {
	schema     *ast.Schema
	federation federation
	sources    []*ast.Source
	external   map[string]bool
	violations []violation.Violation
}

func toViolationCode(apolloCode string) string {
	return federationNamespace + "." + strings.ToLower(apolloCode)
}

func (this federation) toSubgraphViolations(schema *ast.Schema, sources []*ast.Source) []violation.Violation {
	if !this.federated() {
		return nil
	}

	rules := &subgraphRules{schema: schema, federation: this, sources: sources, external: this.toExternalFields(schema)}
	rules.checkKeys()

	if this.federation1Source != "" {
		rules.checkFederation1Externals()
	} else {
		rules.checkProvides()
		rules.checkExternals()
		rules.checkInterfaceKeys()
		rules.checkInterfaceObjects()
		rules.checkShareables()
		rules.checkOverrides()
	}

	return rules.violations
}

func (this *subgraphRules) refuse(apolloCode string, position *ast.Position, coordinate string, details map[string]any) {
	this.violations = append(this.violations, violation.Violation{
		ErrorCode: toViolationCode(apolloCode),
		Path:      coordinate,
		Source:    position.Src.Name,
		Details:   details,
	})
}

func (this *subgraphRules) applications(directives ast.DirectiveList, directive string) ast.DirectiveList {
	names := this.federation.localNamesOf("@" + directive)

	var applied ast.DirectiveList
	for _, application := range directives {
		if slices.Contains(names, application.Name) {
			applied = append(applied, application)
		}
	}

	return applied
}

// types are the object and interface types the SDL declares, in name order.
func (this *subgraphRules) types() []*ast.Definition {
	var types []*ast.Definition
	for _, name := range slices.Sorted(maps.Keys(this.schema.Types)) {
		definition := this.schema.Types[name]
		if !definition.BuiltIn && !this.federation.definesType(name) && (definition.Kind == ast.Object || definition.Kind == ast.Interface) {
			types = append(types, definition)
		}
	}

	return types
}

func (this *subgraphRules) checkKeys() {
	for _, definition := range this.types() {
		for _, key := range this.applications(definition.Directives, graphqlmodel.KeyDirective) {
			this.checkFieldSet(keyFieldSet, key, definition.Name, definition.Name)
		}
	}
}

func (this *subgraphRules) checkProvides() {
	for _, definition := range this.types() {
		for _, field := range definition.Fields {
			coordinate := definition.Name + "." + field.Name

			for _, provides := range this.applications(field.Directives, graphqlmodel.ProvidesDirective) {
				returned := this.schema.Types[field.Type.Name()]

				switch {
				case definition.Kind == ast.Interface:
					this.refuse("PROVIDES_UNSUPPORTED_ON_INTERFACE", provides.Position, coordinate, map[string]any{"interface": definition.Name})
				case this.external[coordinate]:
					this.refuse("EXTERNAL_COLLISION_WITH_ANOTHER_DIRECTIVE", provides.Position, coordinate, map[string]any{"directive": graphqlmodel.ProvidesDirective})
				case !isComposite(returned):
					this.refuse("PROVIDES_ON_NON_OBJECT_FIELD", provides.Position, coordinate, map[string]any{"type": field.Type.String()})
				default:
					this.checkFieldSet(providesFieldSet, provides, returned.Name, coordinate)
				}
			}
		}
	}
}

func (this *subgraphRules) checkFieldSet(kind string, directive *ast.Directive, typeName, coordinate string) {
	value := fieldsOf(directive)
	details := map[string]any{"directive": strings.ToLower(kind), "fields": value.Raw}

	if value.Kind != ast.StringValue && value.Kind != ast.BlockValue {
		this.refuse(kind+"_INVALID_FIELDS_TYPE", directive.Position, coordinate, details)

		return
	}

	selections, parsed := parseSelections(value.Raw)
	if !parsed || len(selections) == 0 || (kind == keyFieldSet && !onlyFields(selections)) {
		this.refuse(kind+"_INVALID_FIELDS", directive.Position, coordinate, details)

		return
	}

	walk := fieldSetWalk{rules: this, kind: kind}
	walk.selections(selections, this.schema.Types[typeName], false)

	if code, field := walk.refusal(); code != "" {
		details["field"] = field
		this.refuse(code, directive.Position, coordinate, details)
	}
}

// fieldSetWalk walks a field set as Apollo reads it: a selection Apollo can't read is the refusal, before any of what
// it checks once the field set reads.
type fieldSetWalk struct {
	rules      *subgraphRules
	kind       string
	unreadable string
	unread     string
	checked    string
	check      string
}

func (this *fieldSetWalk) refuseReading(code, coordinate string) {
	if this.unreadable == "" {
		this.unreadable, this.unread = code, coordinate
	}
}

func (this *fieldSetWalk) refuseCheck(code, coordinate string) {
	if this.check == "" {
		this.check, this.checked = code, coordinate
	}
}

func (this *fieldSetWalk) refusal() (string, string) {
	if this.unreadable != "" {
		return this.unreadable, this.unread
	}

	return this.check, this.checked
}

func (this *fieldSetWalk) selections(selections ast.SelectionSet, owner *ast.Definition, externalAbove bool) {
	for _, selection := range selections {
		switch selection := selection.(type) {
		case *ast.Field:
			this.field(selection, owner, externalAbove)
		case *ast.InlineFragment:
			target := owner
			if selection.TypeCondition != "" {
				target = this.rules.schema.Types[selection.TypeCondition]
			}

			if !isComposite(target) {
				this.refuseReading(this.kind+"_INVALID_FIELDS", selection.TypeCondition)

				continue
			}

			if len(selection.Directives) > 0 {
				this.refuseCheck(this.kind+"_DIRECTIVE_IN_FIELDS_ARG", target.Name)
			}

			this.selections(selection.SelectionSet, target, externalAbove)
		}
	}
}

func (this *fieldSetWalk) field(selection *ast.Field, owner *ast.Definition, externalAbove bool) {
	coordinate := owner.Name + "." + selection.Name
	if selection.Name == "__typename" && len(selection.SelectionSet) == 0 && selection.Alias == selection.Name {
		return
	}

	declared := owner.Fields.ForName(selection.Name)
	if declared == nil || selection.Alias != selection.Name {
		this.refuseReading(this.kind+"_INVALID_FIELDS", coordinate)

		return
	}

	returned := this.rules.schema.Types[declared.Type.Name()]
	if this.kind == keyFieldSet && (returned.Kind == ast.Union || returned.Kind == ast.Interface) {
		this.refuseReading("KEY_FIELDS_SELECT_INVALID_TYPE", coordinate)

		return
	}

	if isComposite(returned) != (len(selection.SelectionSet) > 0) {
		this.refuseReading(this.kind+"_INVALID_FIELDS", coordinate)

		return
	}

	if len(selection.Directives) > 0 {
		this.refuseCheck(this.kind+"_DIRECTIVE_IN_FIELDS_ARG", coordinate)
	}

	if len(declared.Arguments) > 0 {
		this.refuseCheck(this.kind+"_FIELDS_HAS_ARGS", coordinate)
	}

	external := this.rules.external[coordinate]
	if this.kind == providesFieldSet && len(selection.SelectionSet) == 0 && !externalAbove && !external {
		this.refuseCheck("PROVIDES_FIELDS_MISSING_EXTERNAL", coordinate)
	}

	if len(selection.SelectionSet) > 0 {
		below := externalAbove || external || owner.Kind == ast.Interface && this.rules.externalInAnImplementation(owner, selection.Name)
		this.selections(selection.SelectionSet, returned, below)
	}
}

func (this *subgraphRules) externalInAnImplementation(definition *ast.Definition, field string) bool {
	return slices.ContainsFunc(this.schema.GetPossibleTypes(definition), func(implementation *ast.Definition) bool {
		return this.external[implementation.Name+"."+field]
	})
}

func isComposite(definition *ast.Definition) bool {
	return definition != nil && (definition.Kind == ast.Object || definition.Kind == ast.Interface || definition.Kind == ast.Union)
}

// An @external field is there for a @key, a @requires, a @provides, a @fromContext or an interface's field; an
// @external on an interface's field is refused anyway, since an interface resolves nothing.
func (this *subgraphRules) checkExternals() {
	used := this.usedFields()

	for _, definition := range this.types() {
		for _, field := range definition.Fields {
			coordinate := definition.Name + "." + field.Name
			if !this.external[coordinate] {
				continue
			}

			if definition.Kind == ast.Interface {
				this.refuse("EXTERNAL_ON_INTERFACE", field.Position, coordinate, map[string]any{})
			}

			if !used[coordinate] {
				this.refuse("EXTERNAL_UNUSED", field.Position, coordinate, map[string]any{})
			}

			for _, directive := range field.Directives {
				if this.isMerged(directive) {
					this.refuse("MERGED_DIRECTIVE_APPLICATION_ON_EXTERNAL", directive.Position, coordinate, map[string]any{"directive": "@" + directive.Name})
				}
			}
		}
	}
}

func (this *subgraphRules) isMerged(directive *ast.Directive) bool {
	return slices.ContainsFunc(mergedDirectives, func(merged string) bool {
		return "@"+directive.Name == merged || slices.Contains(this.federation.localNamesOf(merged), directive.Name)
	})
}

func (this *subgraphRules) usedFields() map[string]bool {
	used := map[string]bool{}

	for _, definition := range this.types() {
		for _, key := range this.applications(definition.Directives, graphqlmodel.KeyDirective) {
			this.collectTargets(key, definition, used)
		}

		for _, field := range definition.Fields {
			for _, requires := range this.applications(field.Directives, "requires") {
				this.collectTargets(requires, definition, used)
			}

			for _, provides := range this.applications(field.Directives, graphqlmodel.ProvidesDirective) {
				if returned := this.schema.Types[field.Type.Name()]; isComposite(returned) {
					this.collectTargets(provides, returned, used)
				}
			}

			for _, argument := range field.Arguments {
				for _, fromContext := range this.applications(argument.Directives, "fromContext") {
					this.collectContextTargets(fromContext, used)
				}
			}
		}

		if definition.Kind == ast.Interface {
			for _, field := range definition.Fields {
				for _, implementation := range this.schema.GetPossibleTypes(definition) {
					if implementation.Fields.ForName(field.Name) != nil {
						used[implementation.Name+"."+field.Name] = true
					}
				}
			}
		}
	}

	return used
}

// Apollo's upgrade of a Federation 1 subgraph removes each @external no directive uses, so a type left without a field
// is refused where a field returns it.
func (this *subgraphRules) checkFederation1Externals() {
	used := this.usedFields()
	unused := func(definition *ast.Definition, field *ast.FieldDefinition) bool {
		return this.external[definition.Name+"."+field.Name] && !used[definition.Name+"."+field.Name]
	}

	emptied := map[string]bool{}
	for _, definition := range this.types() {
		emptied[definition.Name] = !slices.ContainsFunc(definition.Fields, func(field *ast.FieldDefinition) bool {
			return !strings.HasPrefix(field.Name, "__") && !unused(definition, field)
		})
	}

	for _, definition := range this.types() {
		if !emptied[definition.Name] || !this.returnedByAField(definition.Name, unused) {
			continue
		}

		this.refuse("TYPE_WITH_ONLY_UNUSED_EXTERNAL", definition.Position, definition.Name, map[string]any{})
	}
}

func (this *subgraphRules) returnedByAField(typeName string, removed func(*ast.Definition, *ast.FieldDefinition) bool) bool {
	return slices.ContainsFunc(this.types(), func(definition *ast.Definition) bool {
		return slices.ContainsFunc(definition.Fields, func(field *ast.FieldDefinition) bool {
			return field.Type.Name() == typeName && !removed(definition, field)
		})
	})
}

// A field set that is no string selects nothing.
func (this *subgraphRules) collectTargets(directive *ast.Directive, owner *ast.Definition, used map[string]bool) {
	value := fieldsOf(directive)
	if value.Kind != ast.StringValue && value.Kind != ast.BlockValue {
		return
	}

	if selections, parsed := parseSelections(value.Raw); parsed {
		this.collectSelected(selections, owner, used)
	}
}

func (this *subgraphRules) collectContextTargets(fromContext *ast.Directive, used map[string]bool) {
	field := fromContext.Arguments.ForName("field")
	if field == nil {
		return
	}

	reference := contextReference.FindStringSubmatch(field.Value.Raw)
	if reference == nil {
		return
	}

	selections, parsed := parseSelections(reference[2])
	if !parsed {
		return
	}

	for _, definition := range this.schema.Types {
		for _, context := range this.applications(definition.Directives, "context") {
			if name := context.Arguments.ForName("name"); name != nil && name.Value.Raw == reference[1] {
				this.collectSelected(selections, definition, used)
			}
		}
	}
}

// A field an interface's field set selects is the field of each of its implementations too.
func (this *subgraphRules) collectSelected(selections ast.SelectionSet, owner *ast.Definition, used map[string]bool) {
	if owner == nil {
		return
	}

	for _, selection := range selections {
		switch selection := selection.(type) {
		case *ast.Field:
			declared := owner.Fields.ForName(selection.Name)
			if declared == nil {
				continue
			}

			used[owner.Name+"."+selection.Name] = true
			if owner.Kind == ast.Interface {
				for _, implementation := range this.schema.GetPossibleTypes(owner) {
					if implementation.Fields.ForName(selection.Name) != nil {
						used[implementation.Name+"."+selection.Name] = true
					}
				}
			}

			this.collectSelected(selection.SelectionSet, this.schema.Types[declared.Type.Name()], used)
		case *ast.InlineFragment:
			target := owner
			if selection.TypeCondition != "" {
				target = this.schema.Types[selection.TypeCondition]
			}

			this.collectSelected(selection.SelectionSet, target, used)
		}
	}
}

// Every implementation of an interface with a @key has that @key, resolvable when the interface's is.
func (this *subgraphRules) checkInterfaceKeys() {
	for _, definition := range this.types() {
		if definition.Kind != ast.Interface {
			continue
		}

		for _, key := range this.applications(definition.Directives, graphqlmodel.KeyDirective) {
			fields := toNormalizedFieldSet(fieldsOf(key).Raw)

			var missing, unresolvable []string
			for _, implementation := range this.schema.GetPossibleTypes(definition) {
				index := slices.IndexFunc(this.applications(implementation.Directives, graphqlmodel.KeyDirective), func(own *ast.Directive) bool {
					return toNormalizedFieldSet(fieldsOf(own).Raw) == fields
				})

				switch {
				case index < 0:
					missing = append(missing, implementation.Name)
				case isResolvable(key) && !isResolvable(this.applications(implementation.Directives, graphqlmodel.KeyDirective)[index]):
					unresolvable = append(unresolvable, implementation.Name)
				}
			}

			switch {
			case len(missing) > 0:
				this.refuse("INTERFACE_KEY_NOT_ON_IMPLEMENTATION", key.Position, definition.Name, map[string]any{"fields": fieldsOf(key).Raw, "implementations": strings.Join(missing, ", ")})
			case len(unresolvable) > 0:
				this.refuse("INTERFACE_KEY_NOT_ON_IMPLEMENTATION", key.Position, definition.Name, map[string]any{"fields": fieldsOf(key).Raw, "unresolvable": strings.Join(unresolvable, ", ")})
			}
		}
	}
}

func isResolvable(key *ast.Directive) bool {
	resolvable := key.Arguments.ForName("resolvable")

	return resolvable == nil || resolvable.Value.Raw != "false"
}

// An @interfaceObject stands for an interface's entities, so it is an entity: it has a @key.
func (this *subgraphRules) checkInterfaceObjects() {
	for _, definition := range this.types() {
		for _, interfaceObject := range this.applications(definition.Directives, graphqlmodel.InterfaceObjectDirective) {
			if len(this.applications(definition.Directives, graphqlmodel.KeyDirective)) == 0 {
				this.refuse("INTERFACE_OBJECT_USAGE_ERROR", interfaceObject.Position, definition.Name, map[string]any{})
			}
		}
	}
}

// Only an object's field resolves, so only it is @shareable; on a field, or on one declaration of a type, once.
func (this *subgraphRules) checkShareables() {
	for _, definition := range this.types() {
		for _, field := range definition.Fields {
			coordinate := definition.Name + "." + field.Name
			shareables := this.applications(field.Directives, graphqlmodel.ShareableDirective)

			switch {
			case len(shareables) > 0 && definition.Kind == ast.Interface:
				this.refuse("INVALID_SHAREABLE_USAGE", shareables[0].Position, coordinate, map[string]any{"reason": "interface_field"})
			case len(shareables) > 1:
				this.refuse("INVALID_SHAREABLE_USAGE", shareables[1].Position, coordinate, map[string]any{"reason": "repeated"})
			}
		}
	}

	for _, source := range this.sources {
		document, err := parser.ParseSchema(source)
		if err != nil {
			continue
		}

		for _, declaration := range slices.Concat(document.Definitions, document.Extensions) {
			if shareables := this.applications(declaration.Directives, graphqlmodel.ShareableDirective); declaration.Kind == ast.Object && len(shareables) > 1 {
				this.refuse("INVALID_SHAREABLE_USAGE", shareables[1].Position, declaration.Name, map[string]any{"reason": "repeated"})
			}
		}
	}
}

// An interface's field is resolved by its implementations, and an @interfaceObject's by the subgraphs of the
// interface's entities: neither can take a field over with @override.
func (this *subgraphRules) checkOverrides() {
	for _, definition := range this.types() {
		interfaceObject := len(this.applications(definition.Directives, graphqlmodel.InterfaceObjectDirective)) > 0

		for _, field := range definition.Fields {
			coordinate := definition.Name + "." + field.Name

			for _, override := range this.applications(field.Directives, graphqlmodel.OverrideDirective) {
				switch {
				case definition.Kind == ast.Interface:
					this.refuse("OVERRIDE_ON_INTERFACE", override.Position, coordinate, map[string]any{})
				case interfaceObject:
					this.refuse("OVERRIDE_COLLISION_WITH_ANOTHER_DIRECTIVE", override.Position, coordinate, map[string]any{"directive": graphqlmodel.InterfaceObjectDirective})
				}
			}
		}
	}
}
