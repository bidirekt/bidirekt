package fragmentmapper

import (
	"reflect"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

func ToDeclarations(fragments []contract.Fragment, registry *protocol.Registry) protocol.Declarations {
	declarations := protocol.Declarations{Catalog: map[string]contract.SchemasMap{}}
	generated := map[[2]string]contract.Schema{}

	for _, fragment := range contract.SortedBySource(fragments) {
		schemas := fragment.Root().Mapping("schemas")

		for _, name := range schemas.Keys() {
			declarations.AddSchema(protocol.SchemaDeclaration{
				Source:    fragment.Source,
				Namespace: model.YAMLNamespace,
				Name:      name,
				Schema:    contract.SchemaFromDocument(schemas.Mapping(name)),
			})
		}

		for _, block := range blocksOf(fragment, registry) {
			blockDeclarations := block.plugin.ToDeclarations(block.Block)
			declarations.Resources = append(declarations.Resources, blockDeclarations.Resources...)

			for _, schema := range blockDeclarations.Schemas {
				key := [2]string{schema.Namespace, schema.Name}

				first, declared := generated[key]
				if declared && reflect.DeepEqual(first, schema.Schema) {
					continue
				}

				if !declared {
					generated[key] = schema.Schema
				}

				declarations.AddSchema(schema)
			}

			if blockDeclarations.Extension != nil {
				declarations.AddExtensionPiece(block.Protocol.String(), protocol.ExtensionPiece{
					Source: block.Source,
					Value:  blockDeclarations.Extension,
				})
			}
		}
	}

	return declarations
}

type pluginBlock struct {
	protocol.Block
	plugin protocol.Protocol
}

func blocksOf(fragment contract.Fragment, registry *protocol.Registry) []pluginBlock {
	document := fragment.Root()
	root := contract.NewResourcePath("")

	var blocks []pluginBlock

	consumes := document.Mapping("consumes")
	for _, serviceName := range consumes.Keys() {
		for _, plugin := range registry.Protocols() {
			name := plugin.Protocol().String()
			blocks = append(blocks, pluginBlock{plugin: plugin, Block: protocol.Block{
				Source:           fragment.Source,
				Path:             root.Append("consumes", serviceName, name),
				Document:         consumes.Mapping(serviceName).Mapping(name),
				Direction:        model.Consumes,
				ConsumedProvider: null.NewString(serviceName, serviceName != ""),
				Protocol:         plugin.Protocol(),
			}})
		}
	}

	provides := document.Mapping("provides")
	for _, plugin := range registry.Protocols() {
		name := plugin.Protocol().String()
		blocks = append(blocks, pluginBlock{plugin: plugin, Block: protocol.Block{
			Source:    fragment.Source,
			Path:      root.Append("provides", name),
			Document:  provides.Mapping(name),
			Direction: model.Provides,
			Protocol:  plugin.Protocol(),
		}})
	}

	return blocks
}
