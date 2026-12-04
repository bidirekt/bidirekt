package validator

import (
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

// Only a provider redeclaration is a violation: each consumer declaration is a body, joined when compared.
func duplicateResources(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	declaredIn := map[string]string{}

	for _, declaration := range declarations.Resources {
		if !declaration.Resource.IsProvider() {
			continue
		}

		path := declaration.Path.String()

		first, taken := declaredIn[path]
		if !taken {
			declaredIn[path] = declaration.Source

			continue
		}

		violations = append(violations, violation.Violation{
			ErrorCode: "resource.duplicate",
			Path:      path,
			Source:    declaration.Source,
			Details: map[string]any{
				"resource":   declaration.Resource.Describe(),
				"declaredIn": first,
			},
		})
	}

	return violations
}
