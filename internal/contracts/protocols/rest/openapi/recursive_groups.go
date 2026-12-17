package openapi

import (
	"maps"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
)

// toRecursiveGroups maps each component that reaches itself through $refs to the components of its cycle, sorted by name
// (Tarjan's strongly connected components).
func toRecursiveGroups(openapi *document) map[string][]string {
	edges := map[string][]string{}
	for name, written := range openapi.Components.Schemas {
		edges[name] = toReferencedComponents(written, nil)
	}

	groups := map[string][]string{}
	index, low, onStack := map[string]int{}, map[string]int{}, map[string]bool{}

	var stack []string

	var visit func(name string)
	visit = func(name string) {
		index[name], low[name] = len(index), len(index)
		stack = append(stack, name)
		onStack[name] = true

		for _, next := range edges[name] {
			if _, visited := index[next]; !visited {
				visit(next)
				low[name] = min(low[name], low[next])
			} else if onStack[next] {
				low[name] = min(low[name], index[next])
			}
		}

		if low[name] != index[name] {
			return
		}

		var group []string
		for top := ""; top != name; {
			top = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[top] = false
			group = append(group, top)
		}

		if len(group) > 1 || slices.Contains(edges[name], name) {
			slices.Sort(group)

			for _, member := range group {
				groups[member] = group
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(edges)) {
		if _, visited := index[name]; !visited {
			visit(name)
		}
	}

	return groups
}

// toReferencedComponents are the components every $ref in written points into, deep pointers included.
func toReferencedComponents(written *schema, found []string) []string {
	if written == nil {
		return found
	}

	if segments, isLocal := toPointerSegments(written.Ref); isLocal && len(segments) >= 3 && segments[0] == "components" && segments[1] == "schemas" {
		found = append(found, segments[2])
	}

	children := slices.Concat(slices.Collect(maps.Values(written.Properties)), written.AllOf, written.OneOf, written.AnyOf)
	for _, child := range append(children, written.Items, written.AdditionalProperties) {
		found = toReferencedComponents(child, found)
	}

	return found
}

func toComponentOf(location contract.ResourcePath) (string, bool) {
	inComponent, isComponent := strings.CutPrefix(location.String(), "components;schemas;")
	name, _, _ := strings.Cut(inComponent, ";")

	return name, isComponent
}

// enterRecursiveGroup converts every component of the cycle a location is written in, by name from an empty stack, the
// first time any of them is reached, and keeps every result: each is then the same whatever reached the cycle first.
func (this *conversion) enterRecursiveGroup(key conversionKey) {
	name, isComponent := toComponentOf(key.location)
	group := this.recursiveGroups[name]

	if !isComponent || group == nil {
		return
	}

	entered := [2]string{key.namespace, group[0]}
	if this.enteredGroups[entered] {
		return
	}

	this.enteredGroups[entered] = true

	converting, intersecting, cutAt, keepsEveryResult := this.converting, this.intersecting, this.cutAt, this.keepsEveryResult
	this.converting, this.intersecting, this.keepsEveryResult = map[conversionKey]int{}, map[conversionKey]*refPair{}, true

	direction := toDirection(key.namespace)
	for _, member := range group {
		this.toRefTarget(contract.Schema{Ref: member}, direction)
	}

	this.converting, this.intersecting, this.cutAt, this.keepsEveryResult = converting, intersecting, cutAt, keepsEveryResult
}
