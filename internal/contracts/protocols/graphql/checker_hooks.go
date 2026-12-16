package graphql

import (
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/contracts/schemagraph"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

func (this Plugin) NewReportTree() compatibility_checker.ReportTree {
	return graphqlmodel.ReportTree{}
}

var bodyReadings = map[model.BodyRole]compatibility_checker.BodyReading{
	model.Input: {
		Rules: compatibility_checker.ReadingRules{
			ReaderIsConsumer: false,
			Missing:          model.ReasonPropertyMissingInConsumer,
			Optional:         model.ReasonPropertyOptionalInConsumerRequiredInProvider,
			Nullable:         model.ReasonPropertyNullableInConsumerNotNullableInProvider,
			Unknown:          model.ReasonPropertyMissingInProvider,
			SingleToList:     true,
			Widenings: []compatibility_checker.Widening{
				{Reader: compatibility_checker.SchemaType{Type: model.FloatType}, Producer: compatibility_checker.SchemaType{Type: model.IntegerType}},
				{Reader: compatibility_checker.SchemaType{Type: model.FloatType}, Producer: compatibility_checker.SchemaType{Type: model.NumberType}},
				{Reader: compatibility_checker.SchemaType{Type: model.StringType, Scalar: "ID"}, Producer: compatibility_checker.SchemaType{Type: model.IntegerType}},
			},
			DeclaredName: declaredName,
		},
		Join:           schemagraph.Senders,
		FieldArguments: true,
	},
	model.Output: {
		Rules: compatibility_checker.ReadingRules{
			ReaderIsConsumer:  true,
			Missing:           model.ReasonPropertyMissingInProvider,
			Optional:          model.ReasonPropertyOptionalInProviderRequiredInConsumer,
			Nullable:          model.ReasonPropertyNullableInProviderNotNullableInConsumer,
			OptionalMustExist: true,
			ProvidedFields:    providedTypename,
			DeclaredName:      declaredName,
		},
		Join: schemagraph.Readers,
	},
}

// An object gives its own name as __typename, a union or an interface the names of its members; a graph's types
// come composed, so its @inaccessible members are gone.
func providedTypename(producer schemagraph.Node) map[string]model.Field {
	var names []string

	switch producer.Type() {
	case model.ObjectType:
		if producer.ShapeName() != "" {
			names = []string{producer.ShapeName()}
		}
	case model.UnionType:
		names = memberKeys(producer)
	}

	if len(names) == 0 {
		return nil
	}

	slices.Sort(names)

	return map[string]model.Field{typenameField: {Type: model.EnumType, Members: names}}
}

// The kinds a declared type name may name: a scalar names a custom scalar or a built-in one, an object an object,
// an interface or a union.
var declaredNameKinds = map[string][]string{
	model.ScalarType: {model.ScalarType, model.StringType, model.IntegerType, model.FloatType, model.BooleanType},
	model.ObjectType: {model.ObjectType, model.UnionType},
	model.EnumType:   {model.EnumType},
}

// A client's operation declares each variable by its type's name, and the consumer may declare the name of the type
// it sends or reads; where it does, only a provider type of that name and kind is the one it uses.
func declaredName(consumer, provider schemagraph.Node) (accepted, declared bool) {
	kinds, named := declaredNameKinds[consumer.Type()]
	if !named || consumer.Scalar() == "" {
		return false, false
	}

	return slices.Contains(kinds, provider.Type()) && namedTypeOf(provider) == consumer.Scalar(), true
}

func (this Plugin) BodyReading(body model.BodyRole) compatibility_checker.BodyReading {
	return bodyReadings[body]
}

// A site of a synthesized schema, or of a root field's own body schema, is named by GraphQL coordinates: an argument
// "Query.pet(id:)", "Pet.reviews(first:)[]", what a field returns "Query.pet", "Query.pets[]", and the arguments as a
// whole by their field, "Query.pet". A field the consumer's root schema declares keeps the schema's name, "PetRead.name".
func (this Plugin) FieldName(resource *model.PersistedResource, site schemagraph.Site) (string, bool) {
	typeName, field, interaction, named := siteCoordinate(resource, site)
	if !named {
		return "", false
	}

	coordinate := typeName + "." + field
	switch {
	case site.Path == "":
		return coordinate, true
	case interaction == graphqlmodel.ReturnsInteraction:
		return model.ChildPath(coordinate, site.Path), true
	}

	argument := topSegment(site.Path)

	return coordinate + "(" + argument + ":)" + site.Path[len(argument):], true
}

func topSegment(path string) string {
	parent, segment, _ := model.ParentOf(path)
	for parent != "" {
		parent, segment, _ = model.ParentOf(parent)
	}

	return segment
}

func siteCoordinate(resource *model.PersistedResource, site schemagraph.Site) (typeName, field, interaction string, named bool) {
	if typeName, field, interaction, synthesized := synthesizedSchemaNameToField(site.Schema); synthesized && site.Namespace == graphqlmodel.Namespace {
		return typeName, field, interaction, true
	}

	identity, rootField := resource.Identity.(graphqlmodel.Identity)
	if !rootField || !isBodySchema(resource, site) || (identity.Interaction == graphqlmodel.ReturnsInteraction && namesField(site.Path)) {
		return "", "", "", false
	}

	root := rootTypes[slices.IndexFunc(rootTypes, func(root rootType) bool { return root.operation == identity.Operation })]

	return root.typeName, identity.Field, identity.Interaction, true
}

func isBodySchema(resource *model.PersistedResource, site schemagraph.Site) bool {
	return slices.ContainsFunc(resource.Bodies, func(body model.ResourceBody) bool {
		return body.SchemaName.Valid && body.Namespace == site.Namespace && body.SchemaName.String == site.Schema
	})
}

func namesField(path string) bool {
	for parent, segment, nested := model.ParentOf(path); nested; parent, segment, nested = model.ParentOf(parent) {
		if segment != model.ItemsSegment && segment != model.ValuesSegment && !model.IsMemberSegment(segment) {
			return true
		}
	}

	return false
}

var builtInScalarNames = toBuiltInScalarNames()

func toBuiltInScalarNames() map[string]string {
	names := map[string]string{}
	for name, schema := range builtInScalarSchemas {
		if schema.Scalar == "" {
			names[schema.Type] = name
		}
	}

	// GraphQL has no number: Float is the type a number reads.
	names[model.NumberType] = names[model.FloatType]

	return names
}

var namedShapeTypes = []string{model.ObjectType, model.UnionType, model.MapType, model.EnumType}

// TypeName writes the type as GraphQL does, "[Review!]!", and an enum, union or map without a schema name by its
// values, "enum (AVAILABLE | SOLD)!": an item or value of a shape met again is written by its kind, so a
// self-referencing list ends.
func (this Plugin) TypeName(node schemagraph.Node) (string, bool) {
	return graphqlTypeName(node, map[string]bool{}), true
}

func graphqlTypeName(node schemagraph.Node, writing map[string]bool) string {
	name := node.Type()

	switch shape := node.ShapeKey(); {
	case writing[shape]:
	case node.Type() == model.ArrayType:
		writing[shape] = true
		name = "[" + graphqlTypeName(node.Child(model.ItemsSegment), writing) + "]"
	case namedTypeOf(node) != "":
		name = namedTypeOf(node)
	case node.Type() == model.EnumType:
		name = model.EnumType + " (" + strings.Join(node.Members(), " | ") + ")"
	case node.Type() == model.UnionType:
		name = model.UnionType + " (" + strings.Join(memberKeys(node), " | ") + ")"
	case node.Type() == model.MapType:
		writing[shape] = true
		name = model.MapType + "<" + graphqlTypeName(node.Child(model.ValuesSegment), writing) + ">"
	}

	if !node.Nullable() {
		name += "!"
	}

	return name
}

// namedTypeOf is the GraphQL type name a node has: its scalar or declared name, a built-in scalar's, or its schema's;
// "" for a shape no name names.
func namedTypeOf(node schemagraph.Node) string {
	switch {
	case node.Scalar() != "":
		return node.Scalar()
	case builtInScalarNames[node.Type()] != "":
		return builtInScalarNames[node.Type()]
	case slices.Contains(namedShapeTypes, node.Type()):
		return node.ShapeName()
	default:
		return ""
	}
}

func memberKeys(union schemagraph.Node) []string {
	var keys []string
	for _, segment := range union.Segments() {
		if model.IsMemberSegment(segment) {
			keys = append(keys, model.MemberKey(segment))
		}
	}

	return keys
}
