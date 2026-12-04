package graphql

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/guregu/null"

	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

type rootType struct {
	operation string
	typeName  string
	of        func(graphqlmodel.Roots) string
}

// The query root comes first: a type that is both roots is the query root, as the SDL reads it.
var rootTypes = []rootType{
	{graphqlmodel.QueryOperation, "Query", func(roots graphqlmodel.Roots) string { return roots.Query }},
	{graphqlmodel.MutationOperation, "Mutation", func(roots graphqlmodel.Roots) string { return roots.Mutation }},
}

type composition struct {
	graph                    string
	subgraphs                []subgraph
	enumUses                 map[string]enumUse
	schemas                  model.Schemas
	kinds                    map[string]string
	fields                   map[string][]string
	namedTypes               map[string]string
	interfaceObjectResolvers map[string][]subgraph
	failed                   map[string]bool
	leftOut                  map[string]map[string]string
	errors                   []compositionError
}

// LeftOut is a field the graph can't serve through a root field: that root field returns it without the field, and
// every other root field keeps it.
type LeftOut struct {
	RootField  string
	Coordinate string
	Cause      string
}

type enumUse struct {
	input  bool
	output bool
}

type compositionError struct {
	coordinate string
	subgraphs  []string
	message    string
}

// ToComposedGraph composes a graph from its subgraphs by the Federation 2 rules. The graph is an in-memory
// contract whose resources are hashed under the graph's name, with the fields it leaves out of each root field; when
// it does not compose, the errors come instead, ordered by coordinate and then by subgraph.
func ToComposedGraph(graph string, subgraphs []*model.PersistedContract) (*model.PersistedContract, []LeftOut, []string) {
	composing := newComposition(graph, subgraphs)

	// A step runs only when the ones before it found no error: a root that takes a type's name garbles the schemas.
	for _, step := range []func(){composing.checkRootNames, composing.compose, composing.checkSatisfiability} {
		if len(composing.errors) == 0 {
			step()
		}
	}

	if len(composing.errors) > 0 {
		return nil, nil, composing.sortedErrors()
	}

	return composing.toContract(graph), composing.sortedLeftOut(), nil
}

func (this *composition) compose() {
	this.takeOverrides()
	this.composeTypes()
	this.addInterfaceObjectFields()
	this.removeOutOfGraph()
}

// A root the SDL names otherwise next to a type of its own with the root's default name would join that type.
func (this *composition) checkRootNames() {
	for _, member := range this.subgraphs {
		for _, root := range member.usedRoots {
			this.addError(root.typeName, fmt.Sprintf("%s has a type named %s, but its %s root is %s",
				member.label, root.typeName, root.operation, root.of(member.roots)), member)
		}
	}
}

// The graph has the roots some subgraph declares: a type named Mutation is no mutation root on its own.
func (this *composition) roots() []rootType {
	return slices.DeleteFunc(slices.Clone(rootTypes), func(root rootType) bool {
		return !slices.ContainsFunc(this.subgraphs, func(member subgraph) bool { return root.of(member.roots) != "" })
	})
}

func newComposition(graph string, contracts []*model.PersistedContract) *composition {
	subgraphs := make([]subgraph, 0, len(contracts))
	for _, contract := range contracts {
		subgraphs = append(subgraphs, toSubgraph(contract))
	}

	slices.SortFunc(subgraphs, func(a, b subgraph) int {
		return cmp.Compare(a.name, b.name)
	})

	return &composition{
		graph:                    graph,
		subgraphs:                subgraphs,
		enumUses:                 toEnumUses(subgraphs),
		schemas:                  model.Schemas{},
		kinds:                    map[string]string{},
		fields:                   map[string][]string{},
		namedTypes:               map[string]string{},
		interfaceObjectResolvers: map[string][]subgraph{},
		failed:                   map[string]bool{},
		leftOut:                  map[string]map[string]string{},
	}
}

// An enum is an input where an argument or an input field has its type, and an output where any other field has.
func toEnumUses(subgraphs []subgraph) map[string]enumUse {
	uses := map[string]enumUse{}

	for _, member := range subgraphs {
		for coordinate, kind := range member.kinds {
			enum := member.namedTypes[coordinate]
			if member.kinds[enum] != graphqlmodel.EnumKind {
				continue
			}

			use := uses[enum]
			if kind == graphqlmodel.ArgumentKind || member.kinds[ownerOf(coordinate)] == graphqlmodel.InputKind {
				use.input = true
			} else {
				use.output = true
			}

			uses[enum] = use
		}
	}

	return uses
}

func ownerOf(coordinate string) string {
	owner, _, _ := strings.Cut(coordinate, ".")

	return owner
}

// takeOverrides leaves each field a subgraph takes over with @override to the subgraph at the end of the chain of
// overrides. An @override from a subgraph that is not a member, or one that leads back to its own subgraph, takes
// nothing over: the field stays with every member that resolves it. Nor does an @override with a label: while the
// label moves the field over, both subgraphs serve it.
func (this *composition) takeOverrides() {
	for _, member := range this.subgraphs {
		for _, coordinate := range slices.Sorted(maps.Keys(member.directives)) {
			override, overrides := member.directiveOf(coordinate, graphqlmodel.OverrideDirective)
			origin, found := this.subgraphByName(override.From)
			if overrides && found && override.Label == "" && !this.overridesBackTo(origin, coordinate, member.name) {
				origin.overridden[coordinate] = true
			}
		}
	}
}

// overridesBackTo tells whether the chain of overrides of a field from a subgraph leads to the named one.
func (this *composition) overridesBackTo(from subgraph, coordinate, name string) bool {
	followed := map[string]bool{}
	for current, found := from, true; found && !followed[current.name]; current, found = this.subgraphByName(current.overrideFromOf(coordinate)) {
		if current.name == name {
			return true
		}

		followed[current.name] = true
	}

	return false
}

func (this *composition) subgraphByName(name string) (subgraph, bool) {
	index := slices.IndexFunc(this.subgraphs, func(member subgraph) bool { return member.name == name })
	if index < 0 {
		return subgraph{}, false
	}

	return this.subgraphs[index], true
}

func (this *composition) addError(coordinate, message string, subgraphs ...subgraph) {
	names := make([]string, 0, len(subgraphs))
	for _, member := range subgraphs {
		names = append(names, member.name)
	}

	this.errors = append(this.errors, compositionError{coordinate: coordinate, subgraphs: names, message: message})
}

func (this *composition) sortedErrors() []string {
	slices.SortStableFunc(this.errors, func(a, b compositionError) int {
		return cmp.Or(cmp.Compare(a.coordinate, b.coordinate), slices.Compare(a.subgraphs, b.subgraphs))
	})

	messages := make([]string, 0, len(this.errors))
	for _, composed := range this.errors {
		messages = append(messages, composed.message)
	}

	return messages
}

func (this *composition) sortedLeftOut() []LeftOut {
	var leftOut []LeftOut
	for _, rootField := range slices.Sorted(maps.Keys(this.leftOut)) {
		for _, coordinate := range slices.Sorted(maps.Keys(this.leftOut[rootField])) {
			leftOut = append(leftOut, LeftOut{RootField: rootField, Coordinate: coordinate, Cause: this.leftOut[rootField][coordinate]})
		}
	}

	return leftOut
}

// An element any subgraph marks @inaccessible is out of the graph.
func (this *composition) inaccessible(coordinate string) bool {
	return slices.ContainsFunc(this.subgraphs, func(member subgraph) bool {
		return member.marks(coordinate, graphqlmodel.InaccessibleDirective)
	})
}

func (this *composition) toContract(graph string) *model.PersistedContract {
	contract := &model.PersistedContract{
		ParticipantName: graph,
		Resources:       map[string]model.PersistedResource{},
		Schemas:         map[string]model.Schemas{graphqlmodel.Namespace: this.schemas},
		Extensions:      map[string]any{graphqlmodel.Protocol.String(): graphqlmodel.Extension{Types: this.toTypeInfos()}},
	}

	for _, root := range this.roots() {
		for _, field := range this.fields[root.typeName] {
			rootField := root.typeName + "." + field
			leftOut := this.leftOut[rootField]
			if _, out := leftOut[rootField]; out {
				continue
			}

			arguments := argumentsSchemaName(root.typeName, field)
			if _, taken := this.schemas[arguments]; !taken {
				this.schemas[arguments] = model.Schema{"": {Type: model.ObjectType}}
			}

			returns := returnsSchemaName(root.typeName, field)
			this.schemas[returns] = toReturnsSchema(this.schemas[root.typeName], field)

			catalog := withoutFields(this.schemas, leftOut)
			addComposedResource(contract, graphqlmodel.Identity{Operation: root.operation, Field: field, Interaction: graphqlmodel.ArgumentsInteraction}, model.Input, arguments, catalog)
			addComposedResource(contract, graphqlmodel.Identity{Operation: root.operation, Field: field, Interaction: graphqlmodel.ReturnsInteraction}, model.Output, returns, catalog)
		}
	}

	return contract
}

// A root field that leaves fields out has a catalog of its own without them, under the same type names.
func withoutFields(schemas model.Schemas, leftOut map[string]string) model.Schemas {
	if len(leftOut) == 0 {
		return schemas
	}

	catalog := maps.Clone(schemas)
	for coordinate := range leftOut {
		owner, field, _ := strings.Cut(coordinate, ".")
		catalog[owner] = maps.Clone(catalog[owner])
		deleteLevels(catalog[owner], field)
	}

	return catalog
}

// The graph keeps the kind of each type and the named type of each field and argument, as a subgraph's SDL does.
func (this *composition) toTypeInfos() []graphqlmodel.TypeInfo {
	types := make([]graphqlmodel.TypeInfo, 0, len(this.kinds)+len(this.namedTypes))

	for _, typeName := range slices.Sorted(maps.Keys(this.kinds)) {
		types = append(types, graphqlmodel.TypeInfo{Coordinate: typeName, Kind: this.kinds[typeName]})
	}

	for _, coordinate := range slices.Sorted(maps.Keys(this.namedTypes)) {
		kind := graphqlmodel.FieldKind
		if strings.HasSuffix(coordinate, ":)") {
			kind = graphqlmodel.ArgumentKind
		}

		types = append(types, graphqlmodel.TypeInfo{Coordinate: coordinate, Kind: kind, NamedType: this.namedTypes[coordinate]})
	}

	return types
}

// What a root field returns is its levels in the root type, moved to the top of a schema of their own.
func toReturnsSchema(root model.Schema, field string) model.Schema {
	returns := model.Schema{}

	path := ""
	for level, declared := root[field]; declared; level, declared = root[field+path] {
		level.Arguments = ""
		returns[path] = level
		path += model.ItemsSegment
	}

	return returns
}

func addComposedResource(contract *model.PersistedContract, identity graphqlmodel.Identity, body model.BodyRole, schemaName string, catalog model.Schemas) {
	uploaded := model.UploadedResource{Resource: model.Resource{
		ParticipantName: contract.ParticipantName,
		Direction:       model.Provides,
		Protocol:        graphqlmodel.Protocol,
		Body:            body,
		Identity:        identity,
		Bodies:          []model.ResourceBody{{Namespace: graphqlmodel.Namespace, SchemaName: null.StringFrom(schemaName)}},
	}}

	hash := uploaded.ProviderHash()
	contract.Resources[hash] = model.PersistedResource{
		Resource:     uploaded.Resource,
		ProviderHash: hash,
		Schemas:      map[string]model.Schemas{graphqlmodel.Namespace: catalog},
	}
}

func (this *composition) typeNames() []string {
	names := map[string]bool{}
	for _, member := range this.subgraphs {
		for name := range member.schemas {
			if member.definesType(name) {
				names[name] = true
			}
		}
	}

	return slices.Sorted(maps.Keys(names))
}

func (this *composition) definersOf(typeName string) []subgraph {
	var definers []subgraph
	for _, member := range this.subgraphs {
		if member.definesType(typeName) {
			definers = append(definers, member)
		}
	}

	return definers
}
