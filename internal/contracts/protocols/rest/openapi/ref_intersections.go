package openapi

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/model"
)

// operand is a schema an intersection compares, known by the schemas it intersects, its bases: a ref to a component or
// a deep pointer, or a schema converted where it is written. A schema known by none is unnamed.
type operand struct {
	schema   contract.Schema
	written  *schema
	location keyPath
	bases    []operand
}

// toBases are the bases an operand intersects: a pair's, a ref, the refs of an allOf that writes nothing else, the
// operand converted where it is written, or those an intersection recorded; none for an unnamed one.
func (this *conversion) toBases(named operand, direction direction) []operand {
	switch {
	case named.schema.IsRef():
		if pair, isPair := this.pairs[[2]string{direction.namespace, named.schema.Ref}]; isPair {
			return pair.bases
		}

		return []operand{{schema: contract.Schema{Ref: named.schema.Ref}}}
	case named.written != nil:
		if refs, isAllOfOfRefs := this.toAllOfRefs(named.written, named.location); isAllOfOfRefs {
			return refs
		}

		return []operand{named}
	default:
		return named.bases
	}
}

// toIntersected is schema as the intersection of two operands, known by both of their bases.
func (this *conversion) toIntersected(schema contract.Schema, first, second operand, direction direction) operand {
	firstBases, secondBases := this.toBases(first, direction), this.toBases(second, direction)
	if firstBases == nil || secondBases == nil {
		return operand{schema: schema}
	}

	return toKnownBy(schema, slices.Concat(firstBases, secondBases))
}

// toKnownBy is schema known by bases, each once, in byte order of their names; without bases it is unnamed.
func toKnownBy(schema contract.Schema, bases []operand) operand {
	if len(bases) == 0 {
		return operand{schema: schema}
	}

	slices.SortStableFunc(bases, func(first, second operand) int { return strings.Compare(toBaseName(first), toBaseName(second)) })

	return operand{schema: schema, bases: slices.CompactFunc(bases, func(first, second operand) bool { return toBaseName(first) == toBaseName(second) })}
}

func toBaseName(base operand) string {
	if base.schema.IsRef() {
		return base.schema.Ref
	}

	return toPointerName(base.location.keys())
}

// toMembers are the names of an operand's bases in byte order, none for an unnamed one.
func (this *conversion) toMembers(named operand, direction direction) []string {
	bases := this.toBases(named, direction)
	if bases == nil {
		return nil
	}

	members := make([]string, 0, len(bases))
	for _, base := range bases {
		members = append(members, toBaseName(base))
	}

	return slices.Compact(slices.Sorted(slices.Values(members)))
}

// toAllOfRefs are the refs an allOf that writes nothing else intersects.
func (this *conversion) toAllOfRefs(written *schema, location keyPath) ([]operand, bool) {
	if alternatives, _ := written.alternatives(); written.Ref != "" || len(alternatives) > 0 || len(written.AllOf) == 0 || len(written.Properties) > 0 || len(written.Required) > 0 {
		return nil, false
	}

	var refs []operand

	for index, member := range written.AllOf {
		if member == nil || member.isNull() || member.boolean != nil || member.onlyAnnotates() {
			continue
		}

		if member.Ref == "" {
			return nil, false
		}

		if _, _, found := resolveAs[schema](this, member.Ref, location.Append("allOf", strconv.Itoa(index))); !found {
			return nil, false
		}

		refs = append(refs, operand{schema: contract.Schema{Ref: toRefName(member.Ref)}})
	}

	return refs, len(refs) > 0
}

func (this *conversion) toName(named operand, direction direction) string {
	return strings.Join(this.toMembers(named, direction), " & ")
}

// step leads from a schema to one nested in it: a property, the items or the values.
type step struct {
	segment  string
	property string
}

var (
	itemsStep  = step{segment: "items"}
	valuesStep = step{segment: "additionalProperties"}
)

func propertyStep(name string) step {
	return step{segment: "properties", property: name}
}

func (this step) of(schema contract.Schema) (contract.Schema, bool) {
	var nested *contract.Schema

	switch this.segment {
	case itemsStep.segment:
		nested = schema.Items
	case valuesStep.segment:
		nested = schema.Values
	default:
		if property, isDeclared := schema.Properties[this.property]; isDeclared {
			nested = &property
		}
	}

	if nested == nil {
		return contract.Schema{}, false
	}

	return *nested, true
}

func (this step) writtenIn(written *schema) (*schema, []string) {
	switch this.segment {
	case itemsStep.segment:
		return written.Items, []string{this.segment}
	case valuesStep.segment:
		return written.AdditionalProperties, []string{this.segment}
	default:
		return written.Properties[this.property], []string{this.segment, this.property}
	}
}

// toChild is the operand step leads to in parent, a schema a ref names: in a schema converted where it is written the
// one it holds there, in an intersection the intersection of its bases' ones.
func (this *conversion) toChild(parent operand, step step, direction direction) operand {
	nested, _ := step.of(parent.schema)

	switch {
	case parent.written != nil:
		return this.toWrittenChild(parent, step, nested, direction)
	case parent.bases == nil:
		return operand{schema: nested}
	}

	var bases []operand

	for _, base := range parent.bases {
		target := this.toKnownTarget(base, direction)
		if !hasStep(target.schema, step) {
			continue
		}

		baseBases := this.toBases(this.toChild(target, step, direction), direction)
		if baseBases == nil {
			return operand{schema: nested}
		}

		bases = append(bases, baseBases...)
	}

	return toKnownBy(nested, bases)
}

func hasStep(schema contract.Schema, step step) bool {
	_, has := step.of(schema)

	return has
}

// toWrittenChild is where a schema converted where it is written holds nested: a property is the one its properties
// merge, items and values are written in it.
func (this *conversion) toWrittenChild(parent operand, step step, nested contract.Schema, direction direction) operand {
	written := parent.written
	if alternatives, _ := written.alternatives(); written.boolean != nil || written.Ref != "" || len(alternatives) > 0 || len(written.types()) > 1 {
		return operand{schema: nested}
	}

	if step.segment == "properties" && parent.schema.IsObject() {
		merged, isMerged := this.toMergedProperties(written, parent.location, direction).properties[step.property]
		if !isMerged {
			return operand{schema: nested}
		}

		merged.schema = nested

		return merged
	}

	child, segments := step.writtenIn(written)
	if child == nil || len(written.AllOf) > 0 {
		return operand{schema: nested}
	}

	return operand{schema: nested, written: child, location: parent.location.Append(segments...)}
}

type refIntersection struct {
	schema     contract.Schema
	intersects bool
}

// pair is the intersection of named operands, named by their names in byte order, "A & B". isReferred tells a schema
// refers to it by that name, so the name resolves to the operand the intersection gives back, else to its own schema.
type pair struct {
	name                string
	bases               []operand
	declared, converted operand
	property            string
	location            keyPath
	isReferred          bool
}

// maxIntersections bounds the distinct pairs a document intersects: allOfs nested in recursive schemas can intersect
// a number of sets of schemas exponential in the document.
const maxIntersections = 10000

// toPair is the pair of two operands, or false once the document intersects maxIntersections pairs, refused at the
// allOf where they ran out.
func (this *conversion) toPair(declared, converted operand, property string, location keyPath, direction direction) (*pair, bool) {
	intersected := this.toIntersected(contract.Schema{}, declared, converted, direction)
	name := this.toName(intersected, direction)

	key := [2]string{direction.namespace, name}
	if _, isKnown := this.pairs[key]; !isKnown {
		if len(this.pairs) >= maxIntersections {
			if !this.isTooComplex {
				this.isTooComplex = true
				this.report(allOfTooComplex(this.source, location))
			}

			return nil, false
		}

		this.pairs[key] = &pair{name: name, bases: intersected.bases, declared: declared, converted: converted, property: property, location: location}
	}

	return this.pairs[key], true
}

// toNamedIntersection intersects two named operands, at least one a ref, by the schemas they name, once per direction
// and set of names: an operand that already intersects every name of the other is the intersection, and a pair whose
// name resolved is what it resolved to. Met again inside itself, or before an operand's schema is converted, the pair
// is referred to by its name.
func (this *conversion) toNamedIntersection(
	declared, converted operand,
	property string,
	location keyPath,
	direction direction,
) (contract.Schema, bool) {
	declaredMembers, convertedMembers := this.toMembers(declared, direction), this.toMembers(converted, direction)

	switch {
	case isSubset(convertedMembers, declaredMembers):
		return declared.schema, true
	case isSubset(declaredMembers, convertedMembers):
		return converted.schema, true
	}

	pair, isPaired := this.toPair(declared, converted, property, location, direction)
	if !isPaired {
		return declared.schema, true
	}

	if ref, isResolved := this.pairRefs[[2]string{direction.namespace, pair.name}]; isResolved {
		return contract.Schema{Ref: ref}, true
	}

	key := conversionKey{namespace: direction.namespace, pair: pair.name}

	result := memoized(this, this.intersections, key, func() refIntersection {
		return this.referTo(pair, direction)
	}, func() refIntersection {
		return this.intersect(pair, declared, converted, property, location, direction)
	})

	return result.schema, result.intersects
}

func isSubset(subset, set []string) bool {
	return !slices.ContainsFunc(subset, func(member string) bool { return !slices.Contains(set, member) })
}

// toUnnamedIntersection intersects a ref with an unnamed schema, once per direction and content of that schema; met
// again inside itself, the intersection keeps the ref.
func (this *conversion) toUnnamedIntersection(
	declared, converted operand,
	property string,
	location keyPath,
	direction direction,
) (contract.Schema, bool) {
	ref, unnamed := declared, converted
	if !ref.schema.IsRef() {
		ref, unnamed = converted, declared
	}

	unnamed.schema.Optional, unnamed.schema.Nullable = false, false
	content, _ := json.Marshal(unnamed.schema)
	key := conversionKey{namespace: direction.namespace, pair: this.toName(ref, direction) + " & " + string(content)}

	result := memoized(this, this.intersections, key, func() refIntersection {
		return refIntersection{schema: ref.schema, intersects: true}
	}, func() refIntersection {
		declaredTarget, convertedTarget := this.toKnownTarget(declared, direction), this.toKnownTarget(converted, direction)
		narrower, intersects := this.toNarrowerTarget(declaredTarget, convertedTarget, property, location, direction)

		switch {
		case !intersects:
			return refIntersection{schema: declared.schema}
		case declared.schema.IsRef() && isSameSchema(narrower, declaredTarget.schema):
			return refIntersection{schema: declared.schema, intersects: true}
		case converted.schema.IsRef() && isSameSchema(narrower, convertedTarget.schema):
			return refIntersection{schema: converted.schema, intersects: true}
		default:
			return refIntersection{schema: narrower, intersects: true}
		}
	})

	return result.schema, result.intersects
}

// referTo is a pair by its name, declared before any schema holding it is, so a pair intersected with it later finds it
// resolved.
func (this *conversion) referTo(pair *pair, direction direction) refIntersection {
	pair.isReferred = true
	this.need(direction, pair.name)

	return refIntersection{schema: contract.Schema{Ref: pair.name}, intersects: true}
}

// intersect keeps an operand whose schema the intersection equals, its own name read as that operand's; any other
// intersection of a ref with a schema that holds a ref is declared once under the pair's name, so a pair met in many
// places is written once.
func (this *conversion) intersect(
	pair *pair,
	declared, converted operand,
	property string,
	location keyPath,
	direction direction,
) refIntersection {
	declaredTarget, isDeclaredKnown := this.toTarget(declared, direction)
	convertedTarget, isConvertedKnown := this.toTarget(converted, direction)

	if !isDeclaredKnown || !isConvertedKnown {
		return this.referTo(pair, direction)
	}

	narrower, intersects := this.toNarrowerTarget(declaredTarget, convertedTarget, property, location, direction)

	result, isOperand := operand{schema: narrower}, true

	switch {
	case !intersects:
		result = declared
	case this.isSameAs(narrower, pair.name, declared, declaredTarget, direction):
		result = declared
	case this.isSameAs(narrower, pair.name, converted, convertedTarget, direction):
		result = converted
	default:
		isOperand = false
	}

	if pair.isReferred || !isOperand && (declared.schema.IsRef() || converted.schema.IsRef()) && holdsRef(declared.schema) && holdsRef(converted.schema) {
		result = this.resolvePair(pair, result, direction)
	}

	return refIntersection{schema: result.schema, intersects: intersects}
}

func holdsRef(schema contract.Schema) bool {
	holds := false
	toEverySchema(schema, func(nested contract.Schema) contract.Schema {
		holds = holds || nested.IsRef()

		return nested
	})

	return holds
}

// isSameAs tells an intersection that equals an operand's schema once the pair's own name reads as the operand's.
func (this *conversion) isSameAs(narrower contract.Schema, pairName string, named, target operand, direction direction) bool {
	name := this.toName(named, direction)

	return isSameSchema(toSchemaWithRef(narrower, pairName, name), toSchemaWithRef(target.schema, pairName, name))
}

// resolvePair records what a pair's name resolves to, the first time it resolves: the ref given back, or the schema
// declared under the pair's name.
func (this *conversion) resolvePair(pair *pair, result operand, direction direction) operand {
	key := [2]string{direction.namespace, pair.name}
	if ref, isResolved := this.pairRefs[key]; isResolved {
		return operand{schema: contract.Schema{Ref: ref}}
	}

	if result.schema.IsRef() {
		this.pairRefs[key] = result.schema.Ref

		return result
	}

	this.pairRefs[key] = pair.name
	this.pairSchemas[key] = result.schema

	return operand{schema: contract.Schema{Ref: pair.name}}
}

// toPairSchema is the schema declared under a pair's name, intersected once every operand's schema is converted when
// the pair was referred to before.
func (this *conversion) toPairSchema(pair *pair, direction direction) contract.Schema {
	key := [2]string{direction.namespace, pair.name}
	if _, isResolved := this.pairRefs[key]; !isResolved {
		delete(this.intersections, conversionKey{namespace: direction.namespace, pair: pair.name})
		this.toIntersection(pair.declared, pair.converted, pair.property, pair.location, direction)
	}

	return this.pairSchemas[key]
}

// toTarget is the schema a ref names, past the schemas that are only a ref to a schema of the document already known,
// converted where it is written, or false while it or the object it merges is still being converted; any other operand
// is itself.
func (this *conversion) toTarget(ref operand, direction direction) (operand, bool) {
	target, isKnown := this.toRefTarget(ref, direction)

	for followed := map[string]bool{}; isKnown && target.schema.IsRef() && !followed[target.schema.Ref] && !this.isPair(direction, target.schema.Ref); {
		followed[target.schema.Ref] = true

		next, isNextKnown := this.toRefTarget(operand{schema: contract.Schema{Ref: target.schema.Ref}}, direction)
		if !isNextKnown {
			break
		}

		target = next
	}

	return target, isKnown
}

func (this *conversion) isPair(direction direction, ref string) bool {
	_, isPair := this.pairs[[2]string{direction.namespace, this.toResolvedRef(direction, ref)}]

	return isPair
}

func (this *conversion) toRefTarget(ref operand, direction direction) (operand, bool) {
	if !ref.schema.IsRef() {
		return ref, true
	}

	name := this.toResolvedRef(direction, ref.schema.Ref)

	if pair, isPair := this.pairs[[2]string{direction.namespace, name}]; isPair {
		schema, isResolved := this.pairSchemas[[2]string{direction.namespace, name}]

		return operand{schema: schema, bases: pair.bases}, isResolved
	}

	written, location, isNamed := this.toNamedLocation(name)
	if !isNamed {
		return operand{schema: contract.Schema{Type: model.AnyType}}, true
	}

	if this.isConverting(conversionKey{namespace: direction.namespace, location: location, merges: true}) {
		return operand{}, false
	}

	key := conversionKey{namespace: direction.namespace, location: location}
	target := memoized(this, this.targets, key, func() contract.Schema {
		return contract.Schema{Type: convertingType}
	}, func() contract.Schema {
		return this.toSchema(written, location, direction)
	})

	return operand{schema: target, written: written, location: location}, target.Type != convertingType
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
	return toEverySchema(schema, func(nested contract.Schema) contract.Schema {
		if nested.Ref == from {
			nested.Ref = to
		}

		return nested
	})
}
