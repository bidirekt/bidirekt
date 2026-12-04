package schemamapper

import (
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/model"
)

func ToSchemaModels(catalog contract.SchemasMap, roots []string) model.Schemas {
	schemas := model.Schemas{}

	for _, root := range roots {
		schemaModelsReachableFrom(catalog, root, schemas)
	}

	return schemas
}

// An undeclared name is the validator's to report, so it is skipped here.
func schemaModelsReachableFrom(catalog contract.SchemasMap, name string, schemas model.Schemas) {
	schema, declared := catalog[name]
	if _, converted := schemas[name]; converted || !declared {
		return
	}

	fields := model.Schema{}
	fieldModelsFromSchema(fields, "", schema)
	schemas[name] = fields

	for _, field := range fields {
		for _, reached := range []string{field.Ref, field.Arguments} {
			if reached != "" {
				schemaModelsReachableFrom(catalog, reached, schemas)
			}
		}
	}
}

func fieldModelsFromSchema(fields model.Schema, path string, schema contract.Schema) {
	fields[path] = fieldModelFromSchema(schema)

	for _, child := range schema.Children() {
		fieldModelsFromSchema(fields, model.ChildPath(path, child.Segment), child.Schema)
	}
}

func fieldModelFromSchema(schema contract.Schema) model.Field {
	if schema.IsRef() {
		return model.Field{Optional: schema.Optional, Nullable: schema.Nullable, Ref: schema.Ref, Arguments: schema.Arguments}
	}

	return model.Field{
		Type:      schema.Type,
		Optional:  schema.Optional,
		Nullable:  schema.Nullable,
		Members:   slices.Sorted(slices.Values(schema.Members)),
		Scalar:    schema.Scalar,
		Arguments: schema.Arguments,
	}
}
