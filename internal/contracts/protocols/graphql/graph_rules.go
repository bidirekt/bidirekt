package graphql

import (
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

// A graph is composed from its subgraphs' SDL, so a graph: needs the SDL in the same publish.
func graphWithoutSchema(declarations protocol.Declarations) []violation.Violation {
	extension, _ := declarations.Extensions[graphqlmodel.Protocol.String()].(graphqlmodel.Extension)
	if extension.Graph == "" || slices.Contains(declarations.Formats, formatName) {
		return nil
	}

	return []violation.Violation{{
		ErrorCode: "graph.without_schema",
		Path:      graphqlmodel.GraphPath,
		Source:    extension.GraphSource,
		Details:   map[string]any{"graph": extension.Graph},
	}}
}
