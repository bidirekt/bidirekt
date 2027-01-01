package rest

import (
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

func toLine(checked checkedInteraction, reported model.ReportBreak) breakreport.Line {
	me, other := checked.Participant, checked.Counterpart
	resource := checked.resource()
	status := checked.interaction
	reason, details := reported.Reason, reported.Details
	asConsumer, asProvider := reported.Role == model.RoleConsumer, reported.Role == model.RoleProvider
	onRequest, onResponse := checked.isRequest(), !checked.isRequest()

	line := func(text breakreport.Phrase, fixes []breakreport.Fix) breakreport.Line {
		return breakreport.Line{Text: text, Fixes: fixes, Breaks: []model.ReportBreak{reported}}
	}

	switch {
	case reason == model.ReasonProviderResourceNotFound && asConsumer:
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" calls "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" doesn't provide it")},
			checked.ToFixes("stop calling it", "publish it"))
	case reason == restmodel.ReasonProviderResourceInteractionNotFound && asConsumer && onRequest:
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" sends a request body, but "), breakreport.Name(other), breakreport.Plain(" declares none")},
			checked.ToFixes("stop sending it", "accept a request body"))
	case reason == restmodel.ReasonProviderResourceInteractionNotFound && asConsumer && onResponse && details["providerStatuses"] == "":
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" reads response " + status + ", but "), breakreport.Name(other), breakreport.Plain(" declares no response")},
			checked.ToFixes("stop reading it", "answer "+status))
	case reason == restmodel.ReasonProviderResourceInteractionNotFound && asConsumer && onResponse:
		providerStatuses := orList(details["providerStatuses"])
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" reads response " + status + ", but "), breakreport.Name(other), breakreport.Plain(" answers only " + providerStatuses)},
			checked.ToFixes("read response "+providerStatuses, "answer "+status))
	case reason == model.ReasonProviderResourceNotDeployedInEnvironment && asConsumer:
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" calls "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" is not deployed in "), breakreport.Name(checked.Environment)},
			[]breakreport.Fix{{Participant: other, Action: "deploy it to " + checked.Environment + " first"}})
	case reason == model.ReasonProviderResourceRemovedButStillConsumed && asProvider:
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" removed "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" still calls it")},
			checked.ToFixes("keep it until "+other+" stops calling it", "stop calling it"))
	case reason == restmodel.ReasonProviderResourceInteractionRemovedButStillConsumed && asProvider && onRequest:
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" dropped the request body of "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" still sends it")},
			checked.ToFixes("keep accepting it until "+other+" stops sending it", "stop sending it"))
	case reason == restmodel.ReasonProviderResourceInteractionRemovedButStillConsumed && asProvider && onResponse && details["providerStatuses"] == "":
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" no longer answers "), breakreport.Code(resource), breakreport.Plain(", but "), breakreport.Name(other), breakreport.Plain(" still reads response " + status)},
			checked.ToFixes("keep answering "+status+" until "+other+" stops reading it", "stop reading it"))
	case reason == restmodel.ReasonProviderResourceInteractionRemovedButStillConsumed && asProvider && onResponse:
		providerStatuses := orList(details["providerStatuses"])
		return line(breakreport.Phrase{breakreport.Name(me), breakreport.Plain(" now answers "), breakreport.Code(resource), breakreport.Plain(" only with " + providerStatuses + ", but "), breakreport.Name(other), breakreport.Plain(" still reads response " + status)},
			checked.ToFixes("keep answering "+status+" until "+other+" stops reading it", "read response "+providerStatuses))
	default:
		return breakreport.ToRawLine(reported)
	}
}

func orList(commaList string) string {
	last := strings.LastIndex(commaList, ", ")
	if last < 0 {
		return commaList
	}
	return commaList[:last] + " or " + commaList[last+len(", "):]
}
