package openapi

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

// direction is the side a body travels: a schema is converted once for each, without what only the other side sees.
// An inheritance base declares its properties only where it is read as an object: in a request the provider reads the
// member a consumer sends.
type direction struct {
	namespace              string
	leavesOut              func(property *schema) bool
	declaresBaseProperties bool
}

var (
	requestDirection = direction{
		namespace: restmodel.OpenAPIRequestNamespace,
		leavesOut: func(property *schema) bool { return property.ReadOnly },
	}
	responseDirection = direction{
		namespace:              restmodel.OpenAPIResponseNamespace,
		leavesOut:              func(property *schema) bool { return property.WriteOnly },
		declaresBaseProperties: true,
	}
)

func toDirection(namespace string) direction {
	if namespace == requestDirection.namespace {
		return requestDirection
	}

	return responseDirection
}

type component struct {
	direction direction
	name      string
}

// conversion turns one document into declarations. Locations are where a thing is written in the document, the path of
// its keys, so a $ref moves them to its target.
type conversion struct {
	source       string
	document     *document
	declarations protocol.Declarations
	violations   []violation.Violation
	reported     map[[3]string]bool
	queued       map[[2]string]bool
	queue        []component
	children     map[string][]child
	converting   map[conversionKey]int
	cutAt        int
	merged       map[conversionKey]mergedProperties
	targets      map[conversionKey]contract.Schema
	deepPointers map[string]deepPointer
	// intersections to pairSchemas intersect two named schemas once, see toNamedIntersection.
	intersections map[conversionKey]refIntersection
	pairs         map[[2]string]*pair
	pairRefs      map[[2]string]string
	pairSchemas   map[[2]string]contract.Schema
	isTooComplex  bool
	// recursiveGroups and enteredGroups convert each cycle of components once, see enterRecursiveGroup.
	recursiveGroups  map[string][]string
	enteredGroups    map[[2]string]bool
	keepsEveryResult bool
}

// deepPointer is the schema a $ref below a component points at, declared under the name of its pointer.
type deepPointer struct {
	written  *schema
	location keyPath
}

// conversionKey is a location converted in a direction, either merged as allOf properties or as the target of a ref,
// or a pair intersected in a direction.
type conversionKey struct {
	namespace string
	location  keyPath
	merges    bool
	pair      string
}

func toDeclarations(source string, openapi *document) (protocol.Declarations, []violation.Violation) {
	conversion := &conversion{
		source:          source,
		document:        openapi,
		reported:        map[[3]string]bool{},
		queued:          map[[2]string]bool{},
		children:        map[string][]child{},
		converting:      map[conversionKey]int{},
		cutAt:           math.MaxInt,
		merged:          map[conversionKey]mergedProperties{},
		targets:         map[conversionKey]contract.Schema{},
		deepPointers:    map[string]deepPointer{},
		intersections:   map[conversionKey]refIntersection{},
		pairs:           map[[2]string]*pair{},
		pairRefs:        map[[2]string]string{},
		pairSchemas:     map[[2]string]contract.Schema{},
		recursiveGroups: toRecursiveGroups(openapi),
		enteredGroups:   map[[2]string]bool{},
	}

	conversion.addOperations()

	for len(conversion.queue) > 0 {
		next := conversion.queue[0]
		conversion.queue = conversion.queue[1:]

		schema := conversion.toNamedSchema(next.name, next.direction)

		if ref := conversion.toResolvedRef(next.direction, next.name); ref != next.name {
			conversion.need(next.direction, ref)

			continue
		}

		conversion.addSchema(next.direction, next.name, schema)
	}

	for index, declaration := range conversion.declarations.Schemas {
		conversion.declarations.Schemas[index].Schema = conversion.toDeclaredSchema(toDirection(declaration.Namespace), declaration.Schema)
	}

	conversion.refuseRefCycles()

	return conversion.declarations, conversion.violations
}

// refuseRefCycles refuses schemas that are each only a ref to the next, round to the first: their refs point to nothing.
// A cycle is refused once, at its first schema in byte order.
func (this *conversion) refuseRefCycles() {
	refs := map[[2]string]string{}
	for _, declaration := range this.declarations.Schemas {
		if declaration.Schema.IsRef() {
			refs[[2]string{declaration.Namespace, declaration.Name}] = declaration.Schema.Ref
		}
	}

	for _, start := range slices.SortedFunc(maps.Keys(refs), compareKeys) {
		_, location, isNamed := this.toNamedLocation(start[1])
		_, target, isTargetNamed := this.toNamedLocation(refs[start])

		if isNamed && isTargetNamed && isFirstOfRefCycle(refs, start) {
			this.report(refUnresolved(this.source, location, "#"+string(target)))
		}
	}
}

func isFirstOfRefCycle(refs map[[2]string]string, start [2]string) bool {
	walked := map[string]bool{}

	for name, isRef := refs[start], true; isRef && !walked[name]; name, isRef = refs[[2]string{start[0], name}] {
		if name <= start[1] {
			return name == start[1]
		}

		walked[name] = true
	}

	return false
}

func compareKeys(first, second [2]string) int {
	return cmp.Or(strings.Compare(first[0], second[0]), strings.Compare(first[1], second[1]))
}

// A component reached through several paths is converted once per direction, so its problems are reported once; one
// location may hold a problem per property.
func (this *conversion) report(refusal violation.Violation) {
	property, _ := refusal.Details["property"].(string)
	key := [3]string{refusal.ErrorCode, refusal.Path, property}
	if this.reported[key] {
		return
	}

	this.reported[key] = true
	this.violations = append(this.violations, refusal)
}

// memoized converts each key once. A key reached again while it is being converted is a cycle and is what met gives
// there; a result that met a key converted further up depends on where the conversion entered, so it is not kept,
// unless the conversion entered at the fixed start of a recursive group.
func memoized[T any](this *conversion, done map[conversionKey]T, key conversionKey, met func() T, convert func() T) T {
	if result, isDone := done[key]; isDone {
		return result
	}

	this.enterRecursiveGroup(key)

	if result, isDone := done[key]; isDone {
		return result
	}

	if this.isConverting(key) {
		return met()
	}

	depth := len(this.converting)
	this.converting[key] = depth
	outerCut := this.cutAt
	this.cutAt = math.MaxInt

	result := convert()

	delete(this.converting, key)

	if this.cutAt >= depth || this.keepsEveryResult {
		done[key] = result
	}

	this.cutAt = min(outerCut, this.cutAt)

	return result
}

// isConverting tells a key being converted further up, where whatever depends on it is cut.
func (this *conversion) isConverting(key conversionKey) bool {
	depth, isConverting := this.converting[key]
	if isConverting {
		this.cutAt = min(this.cutAt, depth)
	}

	return isConverting
}

// addSchema declares a schema and needs every schema it refers to.
func (this *conversion) addSchema(direction direction, name string, schema contract.Schema) {
	refs := map[string]bool{}
	toEverySchema(schema, func(nested contract.Schema) contract.Schema {
		if nested.IsRef() {
			refs[nested.Ref] = true
		}

		return nested
	})

	for _, ref := range slices.Sorted(maps.Keys(refs)) {
		this.need(direction, ref)
	}

	this.declarations.Schemas = append(this.declarations.Schemas, protocol.SchemaDeclaration{
		Source:    this.source,
		Namespace: direction.namespace,
		Name:      name,
		Schema:    schema,
	})
}

// need declares the schema in the direction once a declared schema refers to it, so only the schemas a body reaches are
// kept.
func (this *conversion) need(direction direction, name string) {
	key := [2]string{direction.namespace, name}
	if this.queued[key] {
		return
	}

	this.queued[key] = true
	this.queue = append(this.queue, component{direction: direction, name: name})
}

func (this *conversion) resolve(ref string, location keyPath) (node any, target keyPath, found bool) {
	if isExternal(ref) {
		this.report(refExternal(this.source, location, ref))

		return nil, "", false
	}

	segments, isLocal := toPointerSegments(ref)
	if isLocal {
		node, found = this.document.lookup(segments)
	}

	if !found {
		this.report(refUnresolved(this.source, location, ref))

		return nil, "", false
	}

	return node, keyPath("").Append(segments...), true
}

func resolveAs[T any](this *conversion, ref string, location keyPath) (*T, keyPath, bool) {
	node, target, found := this.resolve(ref, location)
	if !found {
		return nil, "", false
	}

	typed, isExpected := node.(*T)
	if !isExpected {
		this.report(refUnresolved(this.source, location, ref))

		return nil, "", false
	}

	return typed, target, true
}

// follow resolves an object written as a $ref until it reaches one written in full; a chain back to itself points to nothing.
func follow[T any](this *conversion, node *T, location keyPath, refOf func(*T) string) (*T, keyPath, bool) {
	followed := map[string]bool{}

	for ref := refOf(node); ref != ""; ref = refOf(node) {
		if followed[ref] {
			this.report(refUnresolved(this.source, location, ref))

			return nil, "", false
		}

		followed[ref] = true

		var found bool
		if node, location, found = resolveAs[T](this, ref, location); !found {
			return nil, "", false
		}
	}

	return node, location, true
}
