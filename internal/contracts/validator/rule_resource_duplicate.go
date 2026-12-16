package validator

import (
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

// Only a provider redeclaration is a violation: each consumer declaration is a body, joined when compared.
func duplicateResources(declarations protocol.Declarations) []violation.Violation {
	var violations []violation.Violation

	firstByHash := map[string]protocol.ResourceDeclaration{}

	for _, declaration := range declarations.Resources {
		if !declaration.Resource.IsProvider() {
			continue
		}

		hash := declaration.Resource.PrimaryHash()

		first, taken := firstByHash[hash]
		if !taken {
			firstByHash[hash] = declaration

			continue
		}

		violations = append(violations, violation.Violation{
			ErrorCode: "resource.duplicate",
			Path:      declaration.Path.String(),
			Source:    declaration.Source,
			Details: map[string]any{
				"resource":   declaration.Resource.Describe(),
				"declaredIn": first.Source,
				"declaredAt": first.Path.String(),
			},
		})
	}

	return violations
}
