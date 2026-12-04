package graphql

import (
	"github.com/bidirekt/bidirekt/internal/contracts/descriptor"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	typeNameKey  = "name"
	argumentsKey = "arguments"
)

func (this Plugin) SchemaVocabulary() descriptor.Vocabulary {
	return descriptor.Vocabulary{
		Types: []descriptor.TypeVocabulary{
			{
				Name:  model.ScalarType,
				Keys:  descriptor.Keys{typeNameKey: func(descriptor.Vocabulary) descriptor.Node { return descriptor.String() }},
				Rules: []descriptor.Rule{scalarRequiresName},
			},
			{Name: model.ObjectType, Takes: []string{typeNameKey}},
			{Name: model.EnumType, Takes: []string{typeNameKey}},
			{Name: model.UnionType, Takes: []string{"properties"}},
		},
		PropertyKeys: descriptor.Keys{argumentsKey: func(descriptor.Vocabulary) descriptor.Node { return descriptor.SchemaRef }},
	}
}

func scalarRequiresName(present descriptor.PresentFields) *violation.Violation {
	if present["ref"] != nil || present["type"] != model.ScalarType || (present[typeNameKey] != nil && present[typeNameKey] != "") {
		return nil
	}

	return &violation.Violation{ErrorCode: "schema.scalar_without_name"}
}
