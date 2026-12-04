package graphql

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"

	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

// reach is a type a query gets to, with the subgraphs that can be at it: the ones that resolved the field leading
// there, each with what the @provides on the path select from it below, and the type it declares the field returns;
// and the contexts the types above it set, each by the nearest type that sets it.
type reach struct {
	typeName   string
	at         []subgraph
	provided   map[string]ast.SelectionSet
	own        map[string]string
	contexts   []contextSet
	coordinate string
}

// state is a reach walked once for every root field: the reaches its fields or members lead to, and the fields it
// serves and the ones it can't, each with the reason.
type state struct {
	reach
	next     []edge
	served   []string
	unserved []unservedField
}

// walk is every state the queries get to, by the order they are first reached in, and the states of each type.
type walk struct {
	states  []state
	indexes map[string]int
	ofType  map[string][]int
}

func (this *walk) enter(next reach) int {
	key := next.key()
	if index, walked := this.indexes[key]; walked {
		return index
	}

	index := len(this.states)
	this.indexes[key] = index
	this.ofType[next.typeName] = append(this.ofType[next.typeName], index)
	this.states = append(this.states, state{reach: next})

	return index
}

// servesFrom tells whether a state of the type that a root field reaches serves the field.
func (this *walk) servesFrom(reached []bool, typeName, field string) bool {
	return slices.ContainsFunc(this.ofType[typeName], func(index int) bool {
		return reached[index] && slices.Contains(this.states[index].served, field)
	})
}

type edge struct {
	field string
	to    int
}

type step struct {
	field string
	to    reach
}

type unservedField struct {
	field      string
	reason     string
	interfaces []string
}

// contextSet is a context a type above sets in a subgraph: only that subgraph's @fromContext reads it.
type contextSet struct {
	subgraph string
	name     string
	typeName string
}

func (this reach) key() string {
	names := make([]string, 0, len(this.at))
	for _, member := range this.at {
		names = append(names, strings.TrimSpace(member.name+" "+this.own[member.name]+" "+formatSelections(this.provided[member.name])))
	}

	contexts := make([]string, 0, len(this.contexts))
	for _, set := range this.contexts {
		contexts = append(contexts, set.subgraph+"/"+set.name+"/"+set.typeName)
	}

	return this.typeName + " " + strings.Join(names, " ") + " " + strings.Join(contexts, " ")
}

// withContextsOf adds the contexts the subgraphs set on the type the query is at, for what is below it: a context set
// again takes the place of the one set further up.
func (this reach) withContextsOf(members []subgraph) reach {
	contexts := slices.Clone(this.contexts)
	for _, member := range members {
		for _, name := range member.contexts[this.typeName] {
			contexts = slices.DeleteFunc(contexts, func(set contextSet) bool { return set.subgraph == member.name && set.name == name })
			contexts = append(contexts, contextSet{subgraph: member.name, name: name, typeName: this.typeName})
		}
	}

	slices.SortFunc(contexts, func(a, b contextSet) int {
		return cmp.Or(cmp.Compare(a.subgraph, b.subgraph), cmp.Compare(a.name, b.name))
	})
	this.contexts = contexts

	return this
}

func (this reach) contextSetFor(member subgraph, read contextRead) (contextSet, bool) {
	index := slices.IndexFunc(this.contexts, func(set contextSet) bool { return set.subgraph == member.name && set.name == read.name })
	if index < 0 {
		return contextSet{}, false
	}

	return this.contexts[index], true
}

// A field whose arguments a subgraph fills from contexts is resolved there only below types that subgraph sets them on.
func (this reach) setsContextsOf(member subgraph, coordinate string) bool {
	return !slices.ContainsFunc(member.contextual[coordinate], func(read contextRead) bool {
		_, set := this.contextSetFor(member, read)

		return !set
	})
}

func (this subgraph) contextNamesOf(coordinate string) []string {
	names := make([]string, 0, len(this.contextual[coordinate]))
	for _, read := range this.contextual[coordinate] {
		names = append(names, read.name)
	}

	return names
}

// unreachedContextOf is the context read of a field whose selection the subgraph can't get from the type that sets it.
func (this *composition) unreachedContextOf(current reach, member subgraph, coordinate string) (contextRead, contextSet, bool) {
	for _, read := range member.contextual[coordinate] {
		set, _ := current.contextSetFor(member, read)
		if !read.selects.parsed || !this.resolvable(reach{typeName: set.typeName, at: []subgraph{member}, provided: map[string]ast.SelectionSet{}, own: map[string]string{}}, read.selects.selections) {
			return read, set, true
		}
	}

	return contextRead{}, contextSet{}, false
}

// below is the reach of a field the subgraphs at resolve: they provide below it what the path's @provides select
// under it, and what the field's own @provides selects.
func (this reach) below(field, coordinate, typeName string, at []subgraph) reach {
	provided := make(map[string]ast.SelectionSet, len(at))
	own := make(map[string]string, len(at))
	for _, member := range at {
		own[member.name] = member.namedTypes[coordinate]
		selected, _ := member.selectedUnder(this.provided[member.name], this.typeName, field)
		if selections := slices.Concat(selected, member.provides[coordinate]); len(selections) > 0 {
			provided[member.name] = selections
		}
	}

	return reach{typeName: typeName, at: at, provided: provided, own: own, contexts: this.contexts, coordinate: coordinate}
}

// checkSatisfiability walks every query the graph allows, from the root types down, and leaves out of a root field
// each field no query through it can get to: the subgraphs that resolve it can't be entered, by a resolvable @key,
// from anywhere the query is at its type. A type reached from the same subgraphs is walked once, so recursion ends,
// and what each root field gets to is then read from the walk.
func (this *composition) checkSatisfiability() {
	walked := &walk{indexes: map[string]int{}, ofType: map[string][]int{}}

	roots := this.roots()
	starts := make([]int, 0, len(roots))
	for _, root := range roots {
		starts = append(starts, walked.enter(reach{typeName: root.typeName, at: this.definersOf(root.typeName)}))
	}

	for index := 0; index < len(walked.states); index++ {
		current := walked.states[index].reach

		var steps []step
		switch this.kinds[current.typeName] {
		case graphqlmodel.ObjectKind:
			steps, walked.states[index].served, walked.states[index].unserved = this.reachFields(current)
		case graphqlmodel.InterfaceKind, graphqlmodel.UnionKind:
			steps = this.reachMembers(current)
		}

		for _, next := range steps {
			to := walked.enter(next.to)
			walked.states[index].next = append(walked.states[index].next, edge{field: next.field, to: to})
		}
	}

	for position, root := range roots {
		for _, field := range this.fields[root.typeName] {
			this.leaveOutUnserved(walked, root, starts[position], field)
		}
	}
}

// A root field leaves out each field a state it gets to can't serve and none of them serves, with the reason the first
// one in the order a query goes down gives.
func (this *composition) leaveOutUnserved(walked *walk, root rootType, start int, field string) {
	rootField := root.typeName + "." + field
	if index := slices.IndexFunc(walked.states[start].unserved, func(unserved unservedField) bool { return unserved.field == field }); index >= 0 {
		this.leaveOut(rootField, rootField, causeOf(root, nil, walked.states[start].unserved[index]))

		return
	}

	arrivals := make([]edge, len(walked.states))
	reached := make([]bool, len(walked.states))
	var order []int

	for _, next := range walked.states[start].next {
		if next.field == field && !reached[next.to] {
			reached[next.to], arrivals[next.to] = true, edge{field: field, to: -1}
			order = append(order, next.to)
		}
	}

	for position := 0; position < len(order); position++ {
		for _, next := range walked.states[order[position]].next {
			if !reached[next.to] {
				reached[next.to], arrivals[next.to] = true, edge{field: next.field, to: order[position]}
				order = append(order, next.to)
			}
		}
	}

	for _, index := range order {
		at := walked.states[index]
		for _, unserved := range at.unserved {
			coordinate := at.typeName + "." + unserved.field
			if _, out := this.leftOut[rootField][coordinate]; out || walked.servesFrom(reached, at.typeName, unserved.field) {
				continue
			}

			cause := causeOf(root, pathTo(arrivals, index), unserved)
			this.leaveOut(rootField, coordinate, cause)

			for _, interfaceName := range unserved.interfaces {
				this.leaveOut(rootField, interfaceName+"."+unserved.field, cause)
			}
		}
	}
}

func pathTo(arrivals []edge, index int) []string {
	var path []string
	for ; index >= 0; index = arrivals[index].to {
		if arrivals[index].field != "" {
			path = append(path, arrivals[index].field)
		}
	}

	slices.Reverse(path)

	return path
}

func causeOf(root rootType, path []string, unserved unservedField) string {
	return fmt.Sprintf("%s %s can't be resolved: %s", root.operation, strings.Join(append(path, unserved.field), "."), unserved.reason)
}

func (this *composition) reachFields(current reach) ([]step, []string, []unservedField) {
	entered := this.enteredFrom(current)
	above := current.withContextsOf(entered)

	var (
		next     []step
		served   []string
		unserved []unservedField
	)

	for _, field := range this.fields[current.typeName] {
		coordinate := current.typeName + "." + field
		resolvers := this.resolversOf(coordinate)
		reachable := slices.DeleteFunc(slices.Clone(resolvers), func(member subgraph) bool { return !containsSubgraph(entered, member) })

		for _, member := range current.at {
			if !containsSubgraph(reachable, member) && member.providesOnPath(current.provided[member.name], current.typeName, field) {
				reachable = append(reachable, member)
			}
		}

		requiresMet := slices.DeleteFunc(slices.Clone(reachable), func(member subgraph) bool { return !this.meetsRequires(current, member, coordinate) })
		contextsSet := slices.DeleteFunc(slices.Clone(requiresMet), func(member subgraph) bool { return !current.setsContextsOf(member, coordinate) })
		satisfied := slices.DeleteFunc(slices.Clone(contextsSet), func(member subgraph) bool {
			_, _, unreached := this.unreachedContextOf(current, member, coordinate)

			return unreached
		})

		unreached := slices.DeleteFunc(labelledSidesOf(coordinate, resolvers), func(member subgraph) bool { return containsSubgraph(satisfied, member) })
		if len(satisfied) > 0 && len(unreached) == 0 {
			next = append(next, step{field: field, to: above.below(field, coordinate, this.namedTypes[coordinate], satisfied)})
			served = append(served, field)

			continue
		}

		missed := resolvers[0]
		for _, stage := range [][]subgraph{reachable, requiresMet, contextsSet} {
			if len(stage) > 0 {
				missed = stage[0]
			}
		}

		if len(unreached) > 0 {
			missed = unreached[0]
		}

		unserved = append(unserved, unservedField{
			field:      field,
			reason:     this.unservedReason(current, coordinate, missed, reachable, requiresMet, contextsSet),
			interfaces: this.interfacesDeclaring(current.typeName, field),
		})
	}

	return next, served, unserved
}

func (this *composition) unservedReason(current reach, coordinate string, missed subgraph, reachable, requiresMet, contextsSet []subgraph) string {
	switch {
	case containsSubgraph(contextsSet, missed):
		read, set, _ := this.unreachedContextOf(current, missed, coordinate)
		if read.selects.parsed {
			return fmt.Sprintf("no resolvable @key leads from %s to what its @fromContext(field: %q) selects on %s", missed.label, read.field, set.typeName)
		}

		return fmt.Sprintf("the @fromContext(field: %q) of %s doesn't select a valid field set", read.field, missed.label)
	case containsSubgraph(requiresMet, missed):
		return fmt.Sprintf("%s fills an argument of %s from the context %s, which no type above it in the query sets",
			missed.label, coordinate, strings.Join(missed.contextNamesOf(coordinate), " and "))
	case containsSubgraph(reachable, missed):
		requires, _ := missed.directiveOf(coordinate, graphqlmodel.RequiresDirective)
		if missed.requires[coordinate].parsed {
			return fmt.Sprintf("no resolvable @key leads from %s to what its @requires(fields: %q) selects on %s", missed.label, requires.Fields, current.typeName)
		}

		return fmt.Sprintf("the @requires(fields: %q) of %s is not a valid field set", requires.Fields, missed.label)
	default:
		return fmt.Sprintf("no resolvable @key leads from %s to %s on %s", current.at[0].label, missed.label, current.typeName)
	}
}

func (this *composition) leaveOut(rootField, coordinate, cause string) {
	if this.leftOut[rootField] == nil {
		this.leftOut[rootField] = map[string]string{}
	}

	if _, out := this.leftOut[rootField][coordinate]; !out {
		this.leftOut[rootField][coordinate] = cause
	}
}

// A field read on an interface is read on each of its implementations: one that can't serve it leaves it out of the
// interface too.
func (this *composition) interfacesDeclaring(implementation, field string) []string {
	var interfaces []string
	for typeName, kind := range this.kinds {
		_, implements := this.schemas[typeName][model.MemberSegment(implementation)]
		_, declares := this.schemas[typeName][field]
		if kind == graphqlmodel.InterfaceKind && implements && declares {
			interfaces = append(interfaces, typeName)
		}
	}

	slices.Sort(interfaces)

	return interfaces
}

// While a labelled @override moves a field over, both its subgraphs serve it: the query must reach each of them.
func labelledSidesOf(coordinate string, resolvers []subgraph) []subgraph {
	var sides []subgraph
	for _, member := range resolvers {
		override, overrides := member.directiveOf(coordinate, graphqlmodel.OverrideDirective)
		origin := slices.IndexFunc(resolvers, func(other subgraph) bool { return other.name == override.From })
		if overrides && override.Label != "" && origin >= 0 {
			sides = append(sides, member, resolvers[origin])
		}
	}

	return sides
}

// A subgraph resolves a field it marks @requires once it gets what the @requires selects: from itself, or from the
// subgraphs its position at the type leads to by resolvable @keys.
func (this *composition) meetsRequires(current reach, member subgraph, coordinate string) bool {
	required, requires := member.requires[coordinate]
	if !requires {
		return true
	}

	if !required.parsed {
		return false
	}

	provided := map[string]ast.SelectionSet{}
	if selected, onPath := current.provided[member.name]; onPath {
		provided[member.name] = selected
	}

	return this.resolvable(reach{typeName: current.typeName, at: []subgraph{member}, provided: provided, own: map[string]string{}}, required.selections)
}

func (this *composition) resolvable(from reach, selections ast.SelectionSet) bool {
	entered := this.enteredFrom(from)

	for _, selection := range selections {
		switch selection := selection.(type) {
		case *ast.Field:
			if selection.Name == "__typename" {
				continue
			}

			coordinate := from.typeName + "." + selection.Name
			resolvers := slices.DeleteFunc(slices.Clone(entered), func(member subgraph) bool {
				return !member.resolves(coordinate) && !member.providesOnPath(from.provided[member.name], from.typeName, selection.Name)
			})

			if len(resolvers) == 0 {
				return false
			}

			if len(selection.SelectionSet) > 0 && !this.resolvable(from.below(selection.Name, coordinate, cmp.Or(this.namedTypes[coordinate], resolvers[0].namedTypes[coordinate]), resolvers), selection.SelectionSet) {
				return false
			}
		case *ast.InlineFragment:
			at := reach{typeName: cmp.Or(selection.TypeCondition, from.typeName), at: from.at, provided: from.provided, own: from.own}
			if !this.resolvable(at, selection.SelectionSet) {
				return false
			}
		}
	}

	return true
}

// A subgraph returns, for a union or an interface, only the members it declares, or the member itself when its field
// returns that member, not the union or the interface the graph joins the field in. A member that a subgraph at the
// union or the interface never returns isn't walked, unless that subgraph marks the interface @interfaceObject.
func (this *composition) reachMembers(current reach) []step {
	members := map[string][]subgraph{}
	for _, segment := range slices.Sorted(maps.Keys(this.schemas[current.typeName])) {
		if !model.IsMemberSegment(segment) {
			continue
		}

		members[model.MemberKey(segment)] = slices.DeleteFunc(slices.Clone(current.at), func(member subgraph) bool {
			_, declares := member.schemas[current.typeName][segment]

			return !declares && current.own[member.name] != model.MemberKey(segment)
		})
	}

	var next []step
	for _, typeName := range slices.Sorted(maps.Keys(members)) {
		at := members[typeName]
		neverReturns := slices.ContainsFunc(current.at, func(member subgraph) bool {
			return !containsSubgraph(at, member) && !member.marks(current.typeName, graphqlmodel.InterfaceObjectDirective)
		})

		if len(at) > 0 && !neverReturns {
			next = append(next, step{to: reach{typeName: typeName, at: at, provided: current.provided, contexts: current.withContextsOf(current.at).contexts}})
		}
	}

	return next
}

// enteredFrom grows the subgraphs at a type by the jumps its resolvable @keys allow: a subgraph is entered when one
// already at the type resolves, or is provided on the path, every field of the key. A root type, reached by a field
// that returns it, enters every subgraph that defines it.
func (this *composition) enteredFrom(current reach) []subgraph {
	typeName := current.typeName
	entered := slices.Clone(current.at)
	root := slices.ContainsFunc(this.roots(), func(root rootType) bool { return root.typeName == typeName })

	for grown := true; grown; {
		grown = false

		for _, member := range this.subgraphs {
			if containsSubgraph(entered, member) {
				continue
			}

			if (root && member.definesType(typeName)) || slices.ContainsFunc(this.keysAt(member, typeName), func(key ast.SelectionSet) bool {
				return slices.ContainsFunc(entered, func(from subgraph) bool {
					return from.resolvesAll(typeName, key, current.provided[from.name])
				})
			}) {
				entered = append(entered, member)
				grown = true
			}
		}
	}

	return entered
}

// keysAt are the resolvable @keys that enter a subgraph at a type: the type's own, or, at an implementation of an
// interface the subgraph marks @interfaceObject, the interface's.
func (this *composition) keysAt(member subgraph, typeName string) []ast.SelectionSet {
	if member.definesType(typeName) {
		return member.keysOf(typeName)
	}

	var keys []ast.SelectionSet
	for coordinate := range member.directives {
		if _, implements := this.schemas[coordinate][model.MemberSegment(typeName)]; implements && member.marks(coordinate, graphqlmodel.InterfaceObjectDirective) {
			keys = append(keys, member.keysOf(coordinate)...)
		}
	}

	return keys
}

// A @key counts only when its field set parses and the subgraph declares every field it selects; any other @key enters
// nowhere.
func (this subgraph) keysOf(typeName string) []ast.SelectionSet {
	var keys []ast.SelectionSet
	for _, directive := range this.directives[typeName] {
		if directive.Directive != graphqlmodel.KeyDirective || !directive.Resolvable {
			continue
		}

		if selections, valid := parseFieldSet(directive.Fields); valid && this.declaresAll(typeName, selections) {
			keys = append(keys, selections)
		}
	}

	return keys
}

func (this subgraph) declaresAll(typeName string, selections ast.SelectionSet) bool {
	for _, selection := range selections {
		field := selection.(*ast.Field)
		coordinate := typeName + "." + field.Name

		if this.kinds[coordinate] != graphqlmodel.FieldKind {
			return false
		}

		if len(field.SelectionSet) > 0 && !this.declaresAll(this.namedTypes[coordinate], field.SelectionSet) {
			return false
		}
	}

	return true
}

func (this subgraph) resolvesAll(typeName string, selections, provided ast.SelectionSet) bool {
	for _, selection := range selections {
		field := selection.(*ast.Field)
		coordinate := typeName + "." + field.Name
		selected, _ := this.selectedUnder(provided, typeName, field.Name)

		if !this.resolves(coordinate) && !this.providesOnPath(provided, typeName, field.Name) {
			return false
		}

		if len(field.SelectionSet) > 0 && !this.resolvesAll(this.namedTypes[coordinate], field.SelectionSet, slices.Concat(selected, this.provides[coordinate])) {
			return false
		}
	}

	return true
}

// A @provides counts only for a field the subgraph declares.
func (this subgraph) providesOnPath(provided ast.SelectionSet, typeName, field string) bool {
	_, selects := this.selectedUnder(provided, typeName, field)

	return selects && this.kinds[typeName+"."+field] == graphqlmodel.FieldKind
}

// selectedUnder tells whether a field set selects a field of a type, and what it selects below the field. An inline
// fragment selects at the type it names, and at every implementation or member of that type.
func (this subgraph) selectedUnder(selections ast.SelectionSet, typeName, field string) (ast.SelectionSet, bool) {
	var below ast.SelectionSet
	selects := false

	for _, selection := range selections {
		switch selection := selection.(type) {
		case *ast.Field:
			if selection.Name == field {
				below, selects = append(below, selection.SelectionSet...), true
			}
		case *ast.InlineFragment:
			_, isMember := this.schemas[selection.TypeCondition][model.MemberSegment(typeName)]
			if selection.TypeCondition == "" || selection.TypeCondition == typeName || isMember {
				fragmentBelow, fragmentSelects := this.selectedUnder(selection.SelectionSet, typeName, field)
				below, selects = append(below, fragmentBelow...), selects || fragmentSelects
			}
		}
	}

	return below, selects
}

func formatSelections(selections ast.SelectionSet) string {
	var written []string
	for _, selection := range selections {
		switch selection := selection.(type) {
		case *ast.Field:
			written = append(written, strings.TrimSpace(selection.Name+" "+formatSelections(selection.SelectionSet)))
		case *ast.InlineFragment:
			written = append(written, "... on "+selection.TypeCondition+" "+formatSelections(selection.SelectionSet))
		}
	}

	if len(written) == 0 {
		return ""
	}

	return "{ " + strings.Join(written, " ") + " }"
}

func (this *composition) resolversOf(coordinate string) []subgraph {
	var resolvers []subgraph
	for _, member := range this.subgraphs {
		if member.resolves(coordinate) {
			resolvers = append(resolvers, member)
		}
	}

	return append(resolvers, this.interfaceObjectResolvers[coordinate]...)
}

func containsSubgraph(subgraphs []subgraph, member subgraph) bool {
	return slices.ContainsFunc(subgraphs, func(other subgraph) bool { return other.name == member.name })
}
