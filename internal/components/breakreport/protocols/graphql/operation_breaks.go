package graphql

import (
	"fmt"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
	"github.com/guregu/null"
)

func toLine(checked checkedOperation, reported model.ReportBreak) breakreport.Line {
	me, other := checked.Participant, checked.Counterpart
	resource := checked.resource()
	reason := reported.Reason
	graph := reported.Details[graphqlmodel.GraphKey]
	asConsumer, asProvider := reported.Role == model.RoleConsumer, reported.Role == model.RoleProvider

	line := func(text breakreport.Phrase, fixes []breakreport.Fix) breakreport.Line {
		return breakreport.Line{Text: text, Fixes: fixes, Breaks: []model.ReportBreak{reported}}
	}
	compositionLine := func(text breakreport.Phrase, fixes []breakreport.Fix) breakreport.Line {
		failed := line(text, fixes)
		failed.Causes = toShownCauses(compositionCauses(reported.Details))
		failed.Graph = null.NewString(graph, graph != "")

		return failed
	}

	subject := breakreport.Phrase{breakreport.Name(me)}
	if asProvider && graph != "" {
		subject = append(subject, viaGraph(graph))
	}

	toDeploy := "it"
	if graph != "" {
		toDeploy = "a subgraph of it"
	}

	switch {
	case reason == graphqlmodel.ReasonProviderGraphNotComposable && asConsumer:
		return compositionLine(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" calls "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(graph), breakreport.Plain(" can't be built in "), breakreport.Name(checked.Environment)},
			[]breakreport.Fix{{Participant: graph + " subgraphs", Action: "make it compose"}})
	case reason == graphqlmodel.ReasonProviderGraphNotComposable && asProvider:
		return compositionLine(append(subject, breakreport.Plain(" makes "), breakreport.Name(graph), breakreport.Plain(" fail to compose in "), breakreport.Name(checked.Environment), breakreport.Plain(", and "), breakreport.Name(other), breakreport.Plain(" calls "), breakreport.Code(resource)),
			[]breakreport.Fix{{Participant: me, Action: "make " + graph + " compose", BeingDeployed: true}})
	case reason == model.ReasonProviderResourceNotFound && asConsumer:
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" calls "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" doesn't provide it")},
			checked.ToFixes("stop calling it", "publish it"))
	case reason == model.ReasonProviderResourceNotDeployedInEnvironment && asConsumer:
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" calls "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" is not deployed in "), breakreport.Name(checked.Environment)},
			[]breakreport.Fix{{Participant: other, Action: "deploy " + toDeploy + " to " + checked.Environment + " first"}})
	case reason == model.ReasonProviderResourceRemovedButStillConsumed && asProvider:
		return line(append(subject, breakreport.Plain(" removed "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" still calls it")),
			checked.ToFixes("keep it until "+other+" stops calling it", "stop calling it"))
	default:
		return breakreport.ToRawLine(reported)
	}
}

const maxShownCauses = 5

func toShownCauses(causes []string) []breakreport.Phrase {
	shown := make([]breakreport.Phrase, 0, maxShownCauses+1)
	for _, cause := range causes[:min(len(causes), maxShownCauses)] {
		shown = append(shown, breakreport.Phrase{breakreport.Plain(cause)})
	}
	if more := len(causes) - maxShownCauses; more > 0 {
		shown = append(shown, breakreport.Phrase{breakreport.Plain(fmt.Sprintf("and %d more", more))})
	}

	return shown
}

// Checks stored before causes existed carry only the first cause.
func compositionCauses(details map[string]string) []string {
	if causes := details[graphqlmodel.CausesKey]; causes != "" {
		return strings.Split(causes, "\n")
	}

	return []string{details[graphqlmodel.CauseKey]}
}

// A subgraph under check breaks a consumer through the graph it belongs to.
func viaGraph(graph string) breakreport.Segment {
	return breakreport.Plain(" (via " + graph + ")")
}
