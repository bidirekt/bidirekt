package rest

import (
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

const bodyPropertyPath = "$"

func toFieldBreak(checked checkedInteraction, reported model.ReportBreak) (breakreport.FieldBreak, bool) {
	sentences, known := toFieldSentences(checked, reported)
	if !known {
		return breakreport.FieldBreak{}, false
	}

	path := reported.Details["property"]
	pathPhrase := breakreport.Phrase{breakreport.Code(`"` + path + `"`)}
	if path == bodyPropertyPath {
		pathPhrase = breakreport.Phrase{breakreport.Plain("the body")}
	}

	broken := checked.ToFieldBreak(reported, pathPhrase, sentences)
	broken.Direction = "response"
	if checked.isRequest() {
		broken.Direction = restmodel.RequestInteraction
	}
	broken.At = append(breakreport.Phrase{breakreport.Code(checked.resource()), breakreport.Plain(" " + interactionPhrase(checked.interaction) + " at ")}, pathPhrase...)
	if broken.CounterpartField != "" {
		broken.At = append(broken.At, breakreport.Plain(" ("), breakreport.Name(checked.Counterpart), breakreport.Plain(": "), breakreport.Code(broken.CounterpartField), breakreport.Plain(")"))
	}
	broken.PlaceOrder = []string{checked.endpoint, checked.method, interactionOrder(checked.interaction), path}

	return broken, true
}

func toFieldSentences(checked checkedInteraction, reported model.ReportBreak) (breakreport.FieldSentences, bool) {
	reason, details := reported.Reason, reported.Details
	if reported.Role != model.RoleConsumer && reported.Role != model.RoleProvider || details["property"] == "" {
		return breakreport.FieldSentences{}, false
	}

	consumer, provider := checked.ToConsumerAndProvider(reported.Role)
	consumerType, providerType := details["consumerPropertyType"], details["providerPropertyType"]
	member := strconv.Quote(details["member"])
	onRequest, onResponse := checked.isRequest(), !checked.isRequest()

	switch {
	case reason == model.ReasonPropertyMissingInProvider && onResponse:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" reads it, but "), breakreport.Name(provider), breakreport.Plain(" doesn't provide it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't provide it, but "), breakreport.Name(consumer), breakreport.Plain(" reads it")},
			ConsumerFix:     "stop reading it, or handle its absence in the code and mark it optional",
			ProviderFix:     "provide it",
		}, true
	case reason == model.ReasonPropertyOptionalInProviderRequiredInConsumer && onResponse:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" requires it, but "), breakreport.Name(provider), breakreport.Plain(" only sometimes provides it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" provides it only sometimes, but "), breakreport.Name(consumer), breakreport.Plain(" requires it")},
			ConsumerFix:     "handle its absence in the code, then mark it optional",
			ProviderFix:     "always provide it",
		}, true
	case reason == model.ReasonPropertyTypeMismatch && onResponse:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" reads it as "), breakreport.Code(consumerType), breakreport.Plain(", but "), breakreport.Name(provider), breakreport.Plain(" provides "), breakreport.Code(providerType)},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" provides it as "), breakreport.Code(providerType), breakreport.Plain(", but "), breakreport.Name(consumer), breakreport.Plain(" reads "), breakreport.Code(consumerType)},
			ConsumerFix:     "read it as " + providerType,
			ProviderFix:     "provide it as " + consumerType,
		}, true
	case reason == model.ReasonPropertyNullableInProviderNotNullableInConsumer && onResponse:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" doesn't accept null, but "), breakreport.Name(provider), breakreport.Plain(" may provide null")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" may provide null, but "), breakreport.Name(consumer), breakreport.Plain(" doesn't accept it")},
			ConsumerFix:     "handle null in the code, then mark it nullable",
			ProviderFix:     "stop providing null",
		}, true
	case reason == model.ReasonPropertyMemberMissingInProvider && onResponse:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" reads "), breakreport.Code(member), breakreport.Plain(", but "), breakreport.Name(provider), breakreport.Plain(" doesn't provide it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't provide "), breakreport.Code(member), breakreport.Plain(", but "), breakreport.Name(consumer), breakreport.Plain(" reads it")},
			ConsumerFix:     "stop reading " + member,
			ProviderFix:     "provide " + member,
		}, true
	case reason == model.ReasonPropertyMissingInConsumer && onRequest:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" doesn't send it, but "), breakreport.Name(provider), breakreport.Plain(" requires it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" requires it, but "), breakreport.Name(consumer), breakreport.Plain(" doesn't send it")},
			ConsumerFix:     "send it",
			ProviderFix:     "stop requiring it, then mark it optional",
		}, true
	case reason == model.ReasonPropertyOptionalInConsumerRequiredInProvider && onRequest:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" sends it only sometimes, but "), breakreport.Name(provider), breakreport.Plain(" requires it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" requires it, but "), breakreport.Name(consumer), breakreport.Plain(" sends it only sometimes")},
			ConsumerFix:     "always send it",
			ProviderFix:     "handle its absence in the code, then mark it optional",
		}, true
	case reason == model.ReasonPropertyTypeMismatch && onRequest:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" sends it as "), breakreport.Code(consumerType), breakreport.Plain(", but "), breakreport.Name(provider), breakreport.Plain(" expects "), breakreport.Code(providerType)},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" expects it as "), breakreport.Code(providerType), breakreport.Plain(", but "), breakreport.Name(consumer), breakreport.Plain(" sends "), breakreport.Code(consumerType)},
			ConsumerFix:     "send " + providerType,
			ProviderFix:     "accept " + consumerType,
		}, true
	case reason == model.ReasonPropertyNullableInConsumerNotNullableInProvider && onRequest:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" may send null, but "), breakreport.Name(provider), breakreport.Plain(" doesn't accept it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't accept null, but "), breakreport.Name(consumer), breakreport.Plain(" may send it")},
			ConsumerFix:     "stop sending null",
			ProviderFix:     "handle null in the code, then mark it nullable",
		}, true
	case reason == model.ReasonPropertyMemberMissingInProvider && onRequest:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" sends "), breakreport.Code(member), breakreport.Plain(", but "), breakreport.Name(provider), breakreport.Plain(" doesn't accept it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't accept "), breakreport.Code(member), breakreport.Plain(", but "), breakreport.Name(consumer), breakreport.Plain(" sends it")},
			ConsumerFix:     "stop sending " + member,
			ProviderFix:     "accept " + member,
		}, true
	default:
		return breakreport.FieldSentences{}, false
	}
}
