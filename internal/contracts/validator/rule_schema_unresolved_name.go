package validator

import (
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

func unresolvedSchemaNames(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	for _, declaration := range declarations.Resources {
		if declaration.WithoutSchema() {
			continue
		}

		if _, declared := declarations.Catalog[declaration.Namespace()][declaration.SchemaName()]; declared {
			continue
		}

		violations = append(violations, violation.Violation{
			ErrorCode: "schema.unresolved_name",
			Path:      declaration.Path.String(),
			Source:    declaration.Source,
			Details: map[string]any{
				"schema":   declaration.SchemaName(),
				"resource": declaration.Resource.Describe(),
			},
		})
	}

	return violations
}
