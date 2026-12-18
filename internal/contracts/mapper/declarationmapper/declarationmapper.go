package declarationmapper

import (
	"github.com/bidirekt/bidirekt/internal/contracts/mapper/schemamapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/model"
)

func ToResourceModels(declarations protocol.Declarations) []model.UploadedResource {
	merged := ToMergedResourceDeclarations(declarations)

	resources := make([]model.UploadedResource, 0, len(merged))
	for _, declaration := range merged {
		resources = append(resources, declaration.Resource)
	}

	return resources
}

func ToSchemaModels(declarations protocol.Declarations) map[string]model.Schemas {
	roots := map[string][]string{}
	for _, declaration := range declarations.Resources {
		if !declaration.WithoutSchema() {
			roots[declaration.Namespace()] = append(roots[declaration.Namespace()], declaration.SchemaName())
		}
	}

	for _, declaration := range declarations.Schemas {
		if declaration.KeepUnreached {
			roots[declaration.Namespace] = append(roots[declaration.Namespace], declaration.Name)
		}
	}

	schemas := make(map[string]model.Schemas, len(declarations.Catalog))
	for namespace, catalog := range declarations.Catalog {
		schemas[namespace] = schemamapper.ToSchemaModels(catalog, roots[namespace])
	}

	return schemas
}
