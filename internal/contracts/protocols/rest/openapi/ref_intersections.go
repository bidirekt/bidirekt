package openapi

import (
	"math"
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
)

type refIntersection struct {
	schema     contract.Schema
	intersects bool
}

// refPair is a pair of refs being intersected: met again inside itself it is the ref name, and isMet tells it was.
type refPair struct {
	name  string
	isMet bool
}

// namesSchema tells a ref whose schema is known: a component, a deep pointer or an intersection already resolved.
func (this *conversion) namesSchema(schema contract.Schema, direction direction) bool {
	if !schema.IsRef() {
		return false
	}

	if _, isPair := this.pairRefs[[2]string{direction.namespace, schema.Ref}]; isPair {
		return true
	}

	_, _, isNamed := this.toNamedLocation(schema.Ref)

	return isNamed
}

// toRefIntersection intersects two refs by the schemas they name, once per direction and pair. Met again inside itself,
// the pair is its own ref "A & B": the intersection is then the operand it gives back, else the schema named "A & B".
func (this *conversion) toRefIntersection(
	declared, converted contract.Schema,
	property string,
	location contract.ResourcePath,
	direction direction,
) (contract.Schema, bool) {
	done := [3]string{direction.namespace, declared.Ref, converted.Ref}
	if result, isDone := this.intersections[done]; isDone {
		return result.schema, result.intersects
	}

	key := conversionKey{namespace: direction.namespace, refPair: [2]string{min(declared.Ref, converted.Ref), max(declared.Ref, converted.Ref)}}
	if depth, isIntersecting := this.converting[key]; isIntersecting {
		this.cutAt = min(this.cutAt, depth)
		pair := this.intersecting[key]
		pair.isMet = true

		return contract.Schema{Ref: pair.name}, true
	}

	declaredTarget, convertedTarget := this.toRefTarget(declared, direction), this.toRefTarget(converted, direction)

	depth := len(this.converting)
	pair := &refPair{name: this.toPairName(direction, declared.Ref, converted.Ref)}
	this.converting[key], this.intersecting[key] = depth, pair
	outerCut := this.cutAt
	this.cutAt = math.MaxInt

	narrower, intersects := this.toNarrowerTarget(declaredTarget, convertedTarget, property, location, direction)

	asDeclared, asConverted := narrower, narrower
	if pair.isMet {
		asDeclared, asConverted = toSchemaWithRef(narrower, pair.name, declared.Ref), toSchemaWithRef(narrower, pair.name, converted.Ref)
	}

	var result refIntersection

	switch {
	case !intersects:
		result = refIntersection{schema: declared}
	case isSameSchema(asDeclared, declaredTarget):
		result = refIntersection{schema: declared, intersects: true}
	case isSameSchema(asConverted, convertedTarget):
		result = refIntersection{schema: converted, intersects: true}
	case pair.isMet:
		result = refIntersection{schema: contract.Schema{Ref: pair.name}, intersects: true}
	default:
		result = refIntersection{schema: narrower, intersects: true}
	}

	if pair.isMet {
		result.schema = this.toPairRef(direction, pair.name, result.schema, narrower)
	}

	delete(this.converting, key)
	delete(this.intersecting, key)

	if this.cutAt >= depth || this.keepsEveryResult {
		this.intersections[done] = result
	}

	this.cutAt = min(outerCut, this.cutAt)

	return result.schema, result.intersects
}

// toPairName names a pair once, by the order the allOf being merged writes its two refs, else declared first.
func (this *conversion) toPairName(direction direction, declared, converted string) string {
	key := [3]string{direction.namespace, min(declared, converted), max(declared, converted)}
	if name, isNamed := this.pairNames[key]; isNamed {
		return name
	}

	first, second := declared, converted
	if declaredAt, convertedAt := slices.Index(this.allOfMembers, declared), slices.Index(this.allOfMembers, converted); declaredAt >= 0 && convertedAt >= 0 && convertedAt < declaredAt {
		first, second = converted, declared
	}

	this.pairNames[key] = first + " & " + second

	return this.pairNames[key]
}

// enterAllOf makes members the allOf being merged until the returned function restores the one it was in.
func (this *conversion) enterAllOf(members []*schema) func() {
	outer := this.allOfMembers

	this.allOfMembers = make([]string, 0, len(members))
	for _, member := range members {
		if member != nil && member.Ref != "" {
			name, isComponent := toComponentName(member.Ref)
			if !isComponent {
				name = toDeepPointerName(member.Ref)
			}

			this.allOfMembers = append(this.allOfMembers, name)
		}
	}

	return func() { this.allOfMembers = outer }
}

// toPairRef records what a pair's own ref resolves to, the first time it resolves: the operand given back, or the
// pair's schema declared under its name.
func (this *conversion) toPairRef(direction direction, name string, resolved, narrower contract.Schema) contract.Schema {
	key := [2]string{direction.namespace, name}
	if ref, isResolved := this.pairRefs[key]; isResolved {
		return contract.Schema{Ref: ref}
	}

	this.pairRefs[key] = resolved.Ref

	if resolved.Ref == name {
		this.pairSchemas[key] = narrower
		this.need(direction, name)
	}

	return resolved
}

// toResolvedRef follows the refs of intersections to the schema they resolved to.
func (this *conversion) toResolvedRef(direction direction, ref string) string {
	followed := map[string]bool{}

	for !followed[ref] {
		followed[ref] = true

		resolved, isPair := this.pairRefs[[2]string{direction.namespace, ref}]
		if !isPair || resolved == ref {
			return ref
		}

		ref = resolved
	}

	return ref
}

func toSchemaWithRef(schema contract.Schema, from, to string) contract.Schema {
	if schema.Ref == from {
		schema.Ref = to
	}

	schema.Items = toPartWithRef(schema.Items, from, to)
	schema.Values = toPartWithRef(schema.Values, from, to)
	schema.Properties = toSchemasWithRef(schema.Properties, from, to)
	schema.UnionMembers = toSchemasWithRef(schema.UnionMembers, from, to)

	return schema
}

func toPartWithRef(part *contract.Schema, from, to string) *contract.Schema {
	if part == nil {
		return nil
	}

	renamed := toSchemaWithRef(*part, from, to)

	return &renamed
}

func toSchemasWithRef(schemas map[string]contract.Schema, from, to string) map[string]contract.Schema {
	if schemas == nil {
		return nil
	}

	renamed := make(map[string]contract.Schema, len(schemas))
	for name, schema := range schemas {
		renamed[name] = toSchemaWithRef(schema, from, to)
	}

	return renamed
}
