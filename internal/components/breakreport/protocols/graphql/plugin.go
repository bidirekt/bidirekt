package graphql

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

type Plugin struct{}

func New() *Plugin {
	return &Plugin{}
}

func (this *Plugin) Protocol() model.Protocol {
	return graphqlmodel.Protocol
}

func (this *Plugin) ReportKey() string {
	return graphqlmodel.ReportKey
}

// ToSection puts what is not about a field on the operation itself: an operation has no interaction to call apart.
func (this *Plugin) ToSection(checked breakreport.CheckedCounterpart, tree json.RawMessage) (breakreport.Section, error) {
	var operations graphqlmodel.ReportTree
	if err := json.Unmarshal(tree, &operations); err != nil {
		return breakreport.Section{}, fmt.Errorf("error decoding the operations tree: %w", err)
	}

	var section breakreport.Section
	for _, operation := range slices.Sorted(maps.Keys(operations)) {
		for _, field := range slices.Sorted(maps.Keys(operations[operation])) {
			checkedField := checkedOperation{CheckedCounterpart: checked, operation: operation, field: field}

			var lines []breakreport.Line
			interactions := operations[operation][field]
			for _, interaction := range slices.Sorted(maps.Keys(interactions)) {
				for _, reported := range interactions[interaction] {
					if fieldBreak, named := toFieldBreak(checkedField, interaction, reported); named {
						section.Fields = append(section.Fields, fieldBreak)
					} else {
						lines = append(lines, toLine(checkedField, reported))
					}
				}
			}

			if len(lines) > 0 {
				section.Resources = append(section.Resources, breakreport.Resource{
					Resource: map[string]string{"protocol": string(graphqlmodel.Protocol), "operation": operation, "field": field},
					Title:    breakreport.Phrase{breakreport.Code(checkedField.resource())},
					Lines:    lines,
				})
			}
		}
	}

	return section, nil
}

type checkedOperation struct {
	breakreport.CheckedCounterpart
	operation string
	field     string
}

func (this checkedOperation) resource() string {
	return this.operation + " " + this.field
}
