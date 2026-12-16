package rest

import (
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

func (this Plugin) ToDeclarations(block protocol.Block) protocol.BlockDeclarations {
	var declarations []protocol.ResourceDeclaration

	for _, endpoint := range block.Document.Keys() {
		normalized := NormalizeEndpoint(endpoint)
		endpointPath := block.Path.Append(endpoint)
		operations := block.Document.Mapping(endpoint)

		for _, method := range Methods() {
			operation := operations.Mapping(method.Name)
			methodPath := endpointPath.Append(method.Name)

			if request, present := operation["request"]; present {
				identity := restmodel.Identity{Endpoint: normalized, Method: method.Name}
				declarations = append(declarations, block.ToResourceDeclaration(methodPath.Append("request"), model.Input, identity, request))
			}

			responses := operation.Mapping("responses")
			for _, status := range responses.Keys() {
				identity := restmodel.Identity{Endpoint: normalized, Method: method.Name, Status: status}
				declarations = append(declarations, block.ToResourceDeclaration(methodPath.Append("responses", status), model.Output, identity, responses[status]))
			}
		}
	}

	return protocol.BlockDeclarations{Resources: declarations}
}
