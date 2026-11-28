package graphql

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/guregu/null"

	"github.com/bidirekt/broker/internal/model"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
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
	errors                   []compositionError
}

type enumUse struct {
	input  bool
	output bool
}

// CompositionError is why a graph does not compose: the code of the Apollo rule it breaks, and the message in our
// words, which never carries the code.
type CompositionError struct {
	Code    string
	Message string
}

type compositionError struct {
	CompositionError
	coordinate string
	subgraphs  []string
}

// ToComposedGraph composes a graph from its subgraphs by the Federation 2 rules. The graph is an in-memory
// contract whose resources are hashed under the graph's name; when it does not compose, the errors come instead,
// ordered by coordinate and then by subgraph.
func ToComposedGraph(graph string, subgraphs []*model.PersistedContract) (*model.PersistedContract, []CompositionError) {
	composing := newComposition(graph, subgraphs)

	// A step runs only when the ones before it found no error: a root that takes a type's name garbles the schemas.
	for _, step := range []func(){composing.checkRootNames, composing.compose, composing.checkImplementations, composing.checkSatisfiability} {
		if len(composing.errors) == 0 {
			step()
		}
	}

	if len(composing.errors) > 0 {
		return nil, composing.sortedErrors()
	}

	return composing.toContract(graph), nil
}

func (this *composition) compose() {
	this.takeOverrides()
	this.composeTypes()
	this.checkQueryRoot()
	this.addInterfaceObjectFields()
	this.checkReferences()
}

// A graph is queried: some subgraph declares the query root, and it stays in the graph. A graph without subgraphs,
// one nothing is deployed in yet, is the empty graph, which a check compares as a provider that has no field.
func (this *composition) checkQueryRoot() {
	if len(this.subgraphs) > 0 && !slices.ContainsFunc(this.subgraphs, func(member subgraph) bool { return member.roots.Query != "" }) {
		this.addError("", "NO_QUERIES", fmt.Sprintf("%s has no query: no subgraph declares one, not %s", this.graph, joinLabels(this.subgraphs)), this.subgraphs...)

		return
	}

	for _, member := range this.subgraphs {
		if member.marks("Query", graphqlmodel.InaccessibleDirective) && member.roots.Query != "" {
			this.addError("Query", "QUERY_ROOT_TYPE_INACCESSIBLE", fmt.Sprintf("%s marks its query root %s @inaccessible", member.label, member.roots.Query), member)
		}
	}
}

// A root the SDL names otherwise next to a type of its own with the root's default name would join that type.
func (this *composition) checkRootNames() {
	for _, member := range this.subgraphs {
		for _, root := range member.usedRoots {
			this.addError(root.typeName, "ROOT_"+strings.ToUpper(root.operation)+"_USED", fmt.Sprintf("%s has a type named %s, but its %s root is %s",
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

// takeOverrides leaves each field a subgraph takes over with @override to that subgraph alone. An @override from a
// subgraph that is not a member is ignored, as in Apollo: the field stays with every member that resolves it.
func (this *composition) takeOverrides() {
	for _, member := range this.subgraphs {
		for _, coordinate := range slices.Sorted(maps.Keys(member.directives)) {
			for _, directive := range member.directives[coordinate] {
				if directive.Directive == graphqlmodel.OverrideDirective {
					this.takeOverride(member, coordinate, directive.From)
				}
			}
		}
	}
}

func (this *composition) takeOverride(member subgraph, coordinate, from string) {
	if from == member.name {
		this.addError(coordinate, "OVERRIDE_FROM_SELF_ERROR", fmt.Sprintf("%s overrides %s from itself", member.label, coordinate), member)

		return
	}

	index := slices.IndexFunc(this.subgraphs, func(other subgraph) bool { return other.name == from })
	if index < 0 {
		member.strayOverrides[coordinate] = from

		return
	}

	origin := this.subgraphs[index]
	if origin.marks(coordinate, graphqlmodel.OverrideDirective) {
		this.addError(coordinate, "OVERRIDE_SOURCE_HAS_OVERRIDE", fmt.Sprintf("%s overrides %s from %s, which overrides it too", member.label, coordinate, origin.name), member, origin)

		return
	}

	if collision, colliding := this.overrideCollision(member, origin, coordinate); colliding {
		this.addError(coordinate, "OVERRIDE_COLLISION_WITH_ANOTHER_DIRECTIVE", collision, member, origin)

		return
	}

	origin.overridden[coordinate] = true
}

// A field taken over keeps no @provides behind, nor is it @external where it is taken to; one the origin resolves
// through an @interfaceObject, for every implementation, can't be taken over for one of them. The field then stays
// with its origin too.
func (this *composition) overrideCollision(member, origin subgraph, coordinate string) (string, bool) {
	typeName, field, _ := strings.Cut(coordinate, ".")

	switch {
	case origin.kinds[coordinate] == graphqlmodel.FieldKind && origin.marks(coordinate, graphqlmodel.ProvidesDirective):
		return fmt.Sprintf("%s overrides %s from %s, which marks it @provides", member.label, coordinate, origin.label), true
	case origin.kinds[coordinate] == graphqlmodel.FieldKind && member.marks(coordinate, graphqlmodel.ExternalDirective):
		return fmt.Sprintf("%s overrides %s, which it marks @external", member.label, coordinate), true
	}

	if origin.definesType(typeName) {
		return "", false
	}

	for _, interfaceName := range this.interfacesOf(typeName) {
		if origin.marks(interfaceName, graphqlmodel.InterfaceObjectDirective) && origin.kinds[interfaceName+"."+field] == graphqlmodel.FieldKind {
			return fmt.Sprintf("%s overrides %s from %s, which resolves it for every implementation of %s through @interfaceObject", member.label, coordinate, origin.label, interfaceName), true
		}
	}

	return "", false
}

func (this *composition) addError(coordinate, code, message string, subgraphs ...subgraph) {
	names := make([]string, 0, len(subgraphs))
	for _, member := range subgraphs {
		names = append(names, member.name)
	}

	this.errors = append(this.errors, compositionError{CompositionError: CompositionError{Code: code, Message: message}, coordinate: coordinate, subgraphs: names})
}

func (this *composition) sortedErrors() []CompositionError {
	slices.SortStableFunc(this.errors, func(a, b compositionError) int {
		return cmp.Or(cmp.Compare(a.coordinate, b.coordinate), slices.Compare(a.subgraphs, b.subgraphs))
	})

	errors := make([]CompositionError, 0, len(this.errors))
	for _, composed := range this.errors {
		errors = append(errors, composed.CompositionError)
	}

	return errors
}

func CompositionMessages(errors []CompositionError) []string {
	var messages []string
	for _, composed := range errors {
		messages = append(messages, composed.Message)
	}

	return messages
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
			arguments := argumentsSchemaName(root.typeName, field)
			if _, taken := this.schemas[arguments]; !taken {
				this.schemas[arguments] = model.Schema{"": {Type: model.ObjectType}}
			}

			returns := returnsSchemaName(root.typeName, field)
			this.schemas[returns] = toReturnsSchema(this.schemas[root.typeName], field)

			addComposedResource(contract, graphqlmodel.Identity{Operation: root.operation, Field: field, Interaction: graphqlmodel.ArgumentsInteraction}, model.Input, arguments)
			addComposedResource(contract, graphqlmodel.Identity{Operation: root.operation, Field: field, Interaction: graphqlmodel.ReturnsInteraction}, model.Output, returns)
		}
	}

	return contract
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

func addComposedResource(contract *model.PersistedContract, identity graphqlmodel.Identity, body model.BodyRole, schemaName string) {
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
		Schemas:      model.CatalogFor(contract.Schemas, uploaded.Bodies),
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
