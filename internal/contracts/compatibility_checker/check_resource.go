package compatibility_checker

import (
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/schemagraph"
	"github.com/bidirekt/bidirekt/internal/model"
)

// A body of FieldArguments is the arguments of the resource's field: its breaks name the argument, as a nested field's do.
type BodyReading struct {
	Rules          ReadingRules
	Join           schemagraph.Join
	FieldArguments bool
}

func (this *CompatibilityChecker) checkResources(checked *model.PersistedResource, counterpart *model.PersistedResource) []ContractBreakingChange {
	return this.checkResourcesSince(checked, counterpart, nil)
}

// base is the provider's resource before the change, or nil: a break it also has at the same path is left out.
func (this *CompatibilityChecker) checkResourcesSince(checked, counterpart, base *model.PersistedResource) []ContractBreakingChange {
	consumer, provider := consumerAndProvider(checked, counterpart)
	hooks := this.hooksOf(consumer.Protocol)
	reading := hooks.BodyReading(consumer.Body)

	read := sides{
		consumer: schemaGraph(hooks, consumer).Root(consumer.Bodies, reading.Join),
		provider: schemaGraph(hooks, provider).Root(provider.Bodies, reading.Join),
	}

	var before sides
	if base != nil {
		before = sides{consumer: read.consumer, provider: schemaGraph(hooks, base).Root(base.Bodies, reading.Join)}
	}

	body := compareBodies(checked, counterpart, reading.Rules, read, before)

	breaks := body.breaks
	if reading.FieldArguments {
		for index := range breaks {
			breaks[index].placeInArgumentsOf("$")
		}
	}

	arguments := hooks.BodyReading(model.Input)

	for _, field := range body.argumentFields {
		comparison := compareBodies(checked, counterpart, arguments.Rules, field.read.argumentsRoot(arguments.Join), field.base.argumentsRoot(arguments.Join))
		for _, argumentBreak := range comparison.breaks {
			argumentBreak.placeInArgumentsOf(field.path)
			breaks = append(breaks, argumentBreak)
		}
	}

	return breaks
}

func schemaGraph(hooks ProtocolHooks, resource *model.PersistedResource) *schemagraph.Graph {
	graph := schemagraph.New(resource.Schemas)
	if namer, names := hooks.(FieldNamer); names {
		graph.NamingFields(func(site schemagraph.Site) (string, bool) { return namer.FieldName(resource, site) })
	}

	if namer, names := hooks.(TypeNamer); names {
		graph.NamingTypes(namer.TypeName)
	}

	return graph
}

func consumerAndProvider(checked, counterpart *model.PersistedResource) (consumer, provider *model.PersistedResource) {
	if checked.IsConsumer() {
		return checked, counterpart
	}

	return counterpart, checked
}

// shapeRead is the node of the reader that reads what the producer gives at a site: a declared type name is read as
// written, never as one item of a list.
func shapeRead(reader, producer schemagraph.Node, rules ReadingRules) schemagraph.Node {
	if _, declared := rules.declaredName(reader, producer); declared {
		return reader
	}

	for rules.SingleToList && reader.Type() == model.ArrayType && producer.Type() != model.ArrayType {
		reader = reader.Child(model.ItemsSegment)
	}

	return reader
}

func acceptsType(reader, producer schemagraph.Node, rules ReadingRules) bool {
	if reader.Type() == model.AnyType {
		return true
	}

	if accepted, declared := rules.declaredName(reader, producer); declared {
		return accepted && (producer.Type() != model.UnionType || readsUnionAsObject(reader, producer, rules))
	}

	if reader.Type() == producer.Type() {
		return reader.Type() != model.ScalarType || reader.Scalar() == producer.Scalar()
	}

	return (reader.Type() == model.NumberType && (producer.Type() == model.IntegerType || producer.Type() == model.FloatType)) ||
		(reader.Type() == model.StringType && producer.Type() == model.EnumType) ||
		readsUnionAsObject(reader, producer, rules) ||
		slices.Contains(rules.Widenings, Widening{Reader: schemaTypeOf(reader), Producer: schemaTypeOf(producer)})
}

func readsUnionAsObject(reader, producer schemagraph.Node, rules ReadingRules) bool {
	return reader.Type() == model.ObjectType && producer.Type() == model.UnionType && (declaresFields(producer) || readsOnlyProvided(reader, producer, rules))
}

// A union may declare the fields every member has; read as an object, it is read by them.
func declaresFields(union schemagraph.Node) bool {
	return slices.ContainsFunc(union.Segments(), func(segment string) bool { return !model.IsMemberSegment(segment) })
}

// A reader of only what the union gives for what it is, as its type name, reads every member alike.
func readsOnlyProvided(reader, union schemagraph.Node, rules ReadingRules) bool {
	provided := rules.providedFields(union)
	segments := reader.Segments()

	return len(segments) > 0 && !slices.ContainsFunc(segments, func(segment string) bool {
		_, isProvided := provided[segment]

		return !isProvided
	})
}

func schemaTypeOf(node schemagraph.Node) SchemaType {
	return SchemaType{Type: node.Type(), Scalar: node.Scalar()}
}
