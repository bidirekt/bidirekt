package rest

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

type Plugin struct{}

func New() *Plugin {
	return &Plugin{}
}

func (this *Plugin) Protocol() model.Protocol {
	return restmodel.Protocol
}

func (this *Plugin) ReportKey() string {
	return restmodel.ReportKey
}

func (this *Plugin) ToSection(checked breakreport.CheckedCounterpart, tree json.RawMessage) (breakreport.Section, error) {
	var endpoints restmodel.ReportTree
	if err := json.Unmarshal(tree, &endpoints); err != nil {
		return breakreport.Section{}, fmt.Errorf("error decoding the endpoints tree: %w", err)
	}

	var section breakreport.Section
	for _, path := range slices.Sorted(maps.Keys(endpoints)) {
		for _, method := range slices.Sorted(maps.Keys(endpoints[path])) {
			resource, fieldBreaks := toResource(checkedInteraction{
				CheckedCounterpart: checked,
				method:             strings.ToUpper(method),
				endpoint:           path,
			}, endpoints[path][method])

			section.Fields = append(section.Fields, fieldBreaks...)
			if len(resource.Lines)+len(resource.Interactions) > 0 {
				section.Resources = append(section.Resources, resource)
			}
		}
	}

	return section, nil
}

func toResource(checked checkedInteraction, interactions map[string][]model.ReportBreak) (breakreport.Resource, []breakreport.FieldBreak) {
	resource := breakreport.Resource{
		Resource: map[string]string{"protocol": string(restmodel.Protocol), "method": checked.method, "path": checked.endpoint},
		Title:    breakreport.Phrase{breakreport.Code(checked.resource())},
	}

	var fieldBreaks []breakreport.FieldBreak
	for _, interaction := range slices.SortedFunc(maps.Keys(interactions), compareInteractions) {
		checked.interaction = interaction

		var lines []breakreport.Line
		for _, reported := range interactions[interaction] {
			// A removed endpoint is reported once per consumed interaction, but it is about the whole endpoint.
			if reported.Reason == model.ReasonProviderResourceRemovedButStillConsumed {
				if len(resource.Lines) == 0 {
					resource.Lines = []breakreport.Line{toLine(checked, reported)}
				}
				resource.Lines[0].Breaks = breakreport.AppendDistinct(resource.Lines[0].Breaks, reported)
				continue
			}

			if fieldBreak, named := toFieldBreak(checked, reported); named {
				fieldBreaks = append(fieldBreaks, fieldBreak)
			} else {
				lines = append(lines, toLine(checked, reported))
			}
		}

		if len(lines) > 0 {
			resource.Interactions = append(resource.Interactions, breakreport.Interaction{Interaction: interactionPhrase(interaction), Lines: lines})
		}
	}

	return resource, fieldBreaks
}

type checkedInteraction struct {
	breakreport.CheckedCounterpart
	method      string
	endpoint    string
	interaction string
}

func (this checkedInteraction) isRequest() bool {
	return this.interaction == restmodel.RequestInteraction
}

func (this checkedInteraction) resource() string {
	return this.method + " " + this.endpoint
}

func compareInteractions(a, b string) int {
	return strings.Compare(interactionOrder(a), interactionOrder(b))
}

// The request comes before every response.
func interactionOrder(interaction string) string {
	if interaction == restmodel.RequestInteraction {
		return ""
	}

	return interaction
}

func interactionPhrase(interaction string) string {
	if interaction == restmodel.RequestInteraction {
		return restmodel.RequestInteraction
	}

	return "response " + interaction
}
