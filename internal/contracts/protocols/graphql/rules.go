package graphql

import (
	"maps"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

func (this Plugin) Rules() []protocol.Rule {
	return []protocol.Rule{graphQLKeysOutsideGraphQL, argumentsNotObject, typenameNotStringOrEnum, inlineMemberInGraphQL, anyInGraphQL, graphWithoutSchema}
}

// The field a consumer reads a type's name by; it names the types it reads as an enum, or reads any name as a string.
const typenameField = "__typename"

// Only a contract file's schemas are written in the GraphQL vocabulary; in a schema a format produced, __typename is a
// property name like any other.
func graphQLKeysOutsideGraphQL(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	for _, reached := range schemasReachedBy(declarations, outsideGraphQL, holdsGraphQLKey) {
		if reached.namespace != model.YAMLNamespace {
			continue
		}

		schema := reached.schema

		if schema.Type == model.ScalarType {
			violations = append(violations, reached.violation("schema.scalar_not_allowed", "type"))
		}

		if declaresArguments(schema) {
			violations = append(violations, reached.violation("schema.arguments_not_allowed", argumentsKey))
		}

		if namedType := namedSchemaType(schema); namedType != "" {
			violations = append(violations, keyNotAllowed(reached, typeNameKey, namedType))
		}

		if declaresTypename(schema) {
			violations = append(violations, reached.violation("schema.typename_not_allowed", typenamePath))
		}
	}

	return violations
}

func holdsGraphQLKey(schema contract.Schema) bool {
	return schema.Type == model.ScalarType || declaresArguments(schema) || namedSchemaType(schema) != "" || declaresTypename(schema)
}

func namedSchemaType(schema contract.Schema) string {
	if (schema.Type == model.ObjectType || schema.Type == model.EnumType) && schema.Scalar != "" {
		return schema.Type
	}

	return ""
}

func declaresTypename(schema contract.Schema) bool {
	_, declared := schema.Properties[typenameField]

	return declared
}

func declaresArguments(schema contract.Schema) bool {
	return schema.Arguments != ""
}

func byGraphQL(reachedBy model.Protocol) bool {
	return reachedBy == graphqlmodel.Protocol
}

func outsideGraphQL(reachedBy model.Protocol) bool {
	return reachedBy != graphqlmodel.Protocol
}

const typenamePath = "properties;" + typenameField

// GraphQL has no unions of scalars: every member of a union GraphQL reaches is a ref.
func inlineMemberInGraphQL(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	for _, reached := range schemasReachedBy(declarations, byGraphQL, holdsInlineMember) {
		for _, key := range slices.Sorted(maps.Keys(reached.schema.UnionMembers)) {
			if reached.schema.UnionMembers[key].Type == "" {
				continue
			}

			violations = append(violations, violation.Violation{
				ErrorCode: "member.inline_not_allowed",
				Path:      reached.documentPath + ";members;" + key,
				Source:    reached.source,
				Details:   map[string]any{"member": key},
			})
		}
	}

	return violations
}

func holdsInlineMember(schema contract.Schema) bool {
	for _, member := range schema.UnionMembers {
		if member.Type != "" {
			return true
		}
	}

	return false
}

func anyInGraphQL(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	for _, reached := range schemasReachedBy(declarations, byGraphQL, isAny) {
		violations = append(violations, violation.Violation{ErrorCode: "schema.any_not_allowed", Path: reached.documentPath + ";type", Source: reached.source})
	}

	return violations
}

func isAny(schema contract.Schema) bool {
	return schema.Type == model.AnyType
}

// A type name is read as one of the names the consumer knows, an enum, or as any name, a string; written in place or by ref.
// An undeclared ref is left to the unresolved ref rules.
func typenameNotStringOrEnum(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	for _, reached := range schemasReachedBy(declarations, byGraphQL, declaresTypename) {
		if typeName, declared := resolvedType(declarations.Catalog[reached.namespace], reached.schema.Properties[typenameField]); declared && typeName != model.EnumType && typeName != model.StringType {
			violations = append(violations, violation.Violation{
				ErrorCode: "schema.typename_not_string_or_enum",
				Path:      reached.documentPath + ";" + typenamePath,
				Source:    reached.source,
				Details:   map[string]any{"type": typeName},
			})
		}
	}

	return violations
}

func resolvedType(catalog contract.SchemasMap, schema contract.Schema) (string, bool) {
	end, _, ends := endOfRefs(catalog, schema)

	return end.Type, ends
}

// endOfRefs follows the refs from a schema to the schema they end on; nullable tells whether a link on the way, the
// schema itself included, is nullable. Refs that reach an undeclared name or loop end nowhere.
func endOfRefs(catalog contract.SchemasMap, schema contract.Schema) (end contract.Schema, nullable, ends bool) {
	nullable = schema.Nullable
	followed := map[string]bool{}

	for schema.IsRef() {
		target, declared := catalog[schema.Ref]
		if !declared || followed[schema.Ref] {
			return contract.Schema{}, false, false
		}

		followed[schema.Ref] = true
		schema = target
		nullable = nullable || schema.Nullable
	}

	return schema, nullable, true
}

// Outside GraphQL an object or enum has no type name, so the key is refused as the core grammar refuses a key of another type.
func keyNotAllowed(reached reachedSchema, key, schemaType string) violation.Violation {
	return violation.Violation{
		ErrorCode: "schema.key_not_allowed",
		Path:      reached.documentPath,
		Source:    reached.source,
		Details:   map[string]any{"key": key, "type": schemaType},
	}
}

// A body of arguments is compared argument by argument, never as a whole, so it must name a non-nullable object, and
// one no GraphQL type names.
func argumentsNotObject(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	for _, declaration := range declarations.Resources {
		if declaration.Resource.Protocol != graphqlmodel.Protocol || declaration.Resource.Body != model.Input || declaration.WithoutSchema() {
			continue
		}

		if details, refused := toArgumentsRefusal(declarations.Catalog[declaration.Namespace()], declaration.SchemaName()); refused {
			violations = append(violations, argumentsNotObjectViolation(declaration.Path.String(), declaration.Source, details))
		}
	}

	for _, reached := range schemasReachedBy(declarations, byGraphQL, declaresArguments) {
		if details, refused := toArgumentsRefusal(declarations.Catalog[reached.namespace], reached.schema.Arguments); refused {
			violations = append(violations, argumentsNotObjectViolation(reached.documentPath+";"+argumentsKey, reached.source, details))
		}
	}

	return violations
}

// The refs from name end on the schema of the arguments; a nullable link anywhere on the way makes them nullable.
// An undeclared name is left to the unresolved ref rules.
func toArgumentsRefusal(catalog contract.SchemasMap, name string) (map[string]any, bool) {
	schema, declared := catalog[name]
	if !declared {
		return nil, false
	}

	end, nullable, ends := endOfRefs(catalog, schema)

	switch {
	case !ends:
		return nil, false
	case end.Type != model.ObjectType:
		return map[string]any{"schema": name, "reason": "not_object", "type": end.Type}, true
	case nullable:
		return map[string]any{"schema": name, "reason": "nullable"}, true
	case end.Scalar != "":
		return map[string]any{"schema": name, "reason": "named", "name": end.Scalar}, true
	default:
		return nil, false
	}
}

func argumentsNotObjectViolation(path, source string, details map[string]any) violation.Violation {
	return violation.Violation{ErrorCode: "schema.arguments_not_object", Path: path, Source: source, Details: details}
}

// reachedSchema is a schema, or one nested in it, where it is written, and the first protocol whose body reaches it.
type reachedSchema struct {
	schema       contract.Schema
	source       string
	namespace    string
	documentPath string
	protocol     model.Protocol
}

func (this reachedSchema) violation(errorCode, key string) violation.Violation {
	return violation.Violation{
		ErrorCode: errorCode,
		Path:      this.documentPath + ";" + key,
		Source:    this.source,
		Details:   map[string]any{"protocol": this.protocol.String()},
	}
}

// Each schema a body of an accepted protocol reaches is walked once, so a schema many bodies reach is reported once,
// where it is written. Only the schemas the rule keeps are returned: most schemas hold nothing a rule looks at.
func schemasReachedBy(declarations protocol.Declarations, reaches func(model.Protocol) bool, keeps func(contract.Schema) bool) []reachedSchema {
	walk := reachedSchemasWalk{declarations: declarations, keeps: keeps, sources: map[[2]string]string{}, visited: map[[2]string]bool{}}
	for _, declaration := range declarations.Schemas {
		key := [2]string{declaration.Namespace, declaration.Name}
		if _, declared := walk.sources[key]; !declared {
			walk.sources[key] = declaration.Source
		}
	}

	for _, declaration := range declarations.Resources {
		if reaches(declaration.Resource.Protocol) && !declaration.WithoutSchema() {
			walk.visit(declaration.Namespace(), declaration.SchemaName(), declaration.Resource.Protocol)
		}
	}

	return walk.reached
}

type reachedSchemasWalk struct {
	declarations protocol.Declarations
	keeps        func(contract.Schema) bool
	sources      map[[2]string]string
	visited      map[[2]string]bool
	reached      []reachedSchema
}

func (this *reachedSchemasWalk) visit(namespace, name string, reachedBy model.Protocol) {
	key := [2]string{namespace, name}
	schema, declared := this.declarations.Catalog[namespace][name]
	if this.visited[key] || !declared {
		return
	}

	this.visited[key] = true
	this.walk(schema, namespace, this.sources[key], append(make([]string, 0, 16), "schemas", name), reachedBy)
}

// Children is not used: it sorts and copies every child, and this walk runs on every contract, of every protocol.
func (this *reachedSchemasWalk) walk(schema contract.Schema, namespace, source string, documentPath []string, reachedBy model.Protocol) {
	if this.keeps(schema) {
		this.reached = append(this.reached, reachedSchema{
			schema:       schema,
			source:       source,
			namespace:    namespace,
			documentPath: strings.Join(documentPath, ";"),
			protocol:     reachedBy,
		})
	}

	if schema.IsRef() {
		this.visit(namespace, schema.Ref, reachedBy)
	}

	// Outside GraphQL the arguments themselves are refused, so what they hold is not reported again.
	if schema.Arguments != "" && reachedBy == graphqlmodel.Protocol {
		this.visit(namespace, schema.Arguments, reachedBy)
	}

	for name, property := range schema.Properties {
		this.walk(property, namespace, source, append(documentPath, "properties", name), reachedBy)
	}

	for key, member := range schema.UnionMembers {
		this.walk(member, namespace, source, append(documentPath, "members", key), reachedBy)
	}

	if schema.Items != nil {
		this.walk(*schema.Items, namespace, source, append(documentPath, "items"), reachedBy)
	}

	if schema.Values != nil {
		this.walk(*schema.Values, namespace, source, append(documentPath, "values"), reachedBy)
	}
}
