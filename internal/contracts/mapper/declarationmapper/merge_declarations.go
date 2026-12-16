package declarationmapper

import "github.com/bidirekt/bidirekt/internal/contracts/protocol"

// A provider declared twice is a violation the validator reports before this runs, so the first one wins here.
func ToMergedResourceDeclarations(declarations protocol.Declarations) []protocol.ResourceDeclaration {
	merged := make([]protocol.ResourceDeclaration, 0, len(declarations.Resources))
	indexByHash := make(map[string]int, len(declarations.Resources))

	for _, declaration := range declarations.Resources {
		hash := declaration.Resource.PrimaryHash()

		index, seen := indexByHash[hash]
		if !seen {
			indexByHash[hash] = len(merged)
			merged = append(merged, declaration)

			continue
		}

		if declaration.Resource.IsProvider() {
			continue
		}

		merged[index].Resource.Bodies = append(merged[index].Resource.Bodies, declaration.Resource.Bodies...)
	}

	return merged
}
