package graphql

import (
	"slices"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
	"github.com/guregu/null"
)

func toFieldBreak(checked checkedOperation, interaction string, reported model.ReportBreak) (breakreport.FieldBreak, bool) {
	path, argument := reported.Details["property"], reported.Details["argument"]
	// A break with an argument is about what the consumer sends, even when it is reported under returns.
	direction := graphqlmodel.ReturnsInteraction
	if interaction == graphqlmodel.ArgumentsInteraction || argument != "" {
		direction = graphqlmodel.ArgumentsInteraction
	}

	sentences, known := toFieldSentences(checked, direction, reported)
	if !known {
		return breakreport.FieldBreak{}, false
	}

	graph := reported.Details[graphqlmodel.GraphKey]
	// Every sentence of a provider under check opens with its name.
	if graph != "" {
		sentences.ProviderChecked = slices.Insert(sentences.ProviderChecked, 1, viaGraph(graph))
	}
	if graph == "" && checked.IsGraph {
		graph = checked.Counterpart
	}

	broken := checked.ToFieldBreak(reported, breakreport.Phrase{quoted(path)}, sentences)
	broken.Direction = direction
	broken.Graph = null.NewString(graph, graph != "")
	broken.At = breakreport.Phrase{breakreport.Code(checked.resource()), breakreport.Plain(" " + interaction)}
	// Every break of the arguments is placed at "$" and names its argument.
	if interaction != graphqlmodel.ArgumentsInteraction {
		broken.At = append(broken.At, breakreport.Plain(" at "), quoted(path))
	}
	if argument != "" {
		broken.At = append(broken.At, breakreport.Plain(" (argument "), quoted(argument), breakreport.Plain(")"))
	}
	if broken.CounterpartField != "" && broken.CounterpartField != broken.Field.String() {
		broken.At = append(broken.At, breakreport.Plain(" ("), breakreport.Name(checked.Counterpart), breakreport.Plain(": "), breakreport.Code(broken.CounterpartField), breakreport.Plain(")"))
	}
	broken.PlaceOrder = []string{checked.resource(), interaction, path, argument}

	return broken, true
}

func toFieldSentences(checked checkedOperation, direction string, reported model.ReportBreak) (breakreport.FieldSentences, bool) {
	reason, details := reported.Reason, reported.Details
	if reported.Role != model.RoleConsumer && reported.Role != model.RoleProvider || details["property"] == "" {
		return breakreport.FieldSentences{}, false
	}

	consumer, provider := checked.ToConsumerAndProvider(reported.Role)
	consumerType, providerType := details["consumerPropertyType"], details["providerPropertyType"]
	member := strconv.Quote(details["member"])
	onArguments, onReturns := direction == graphqlmodel.ArgumentsInteraction, direction == graphqlmodel.ReturnsInteraction

	switch {
	case reason == model.ReasonPropertyMissingInProvider && onReturns:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" reads it, but "), breakreport.Name(provider), breakreport.Plain(" doesn't provide it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't provide it, but "), breakreport.Name(consumer), breakreport.Plain(" reads it")},
			ConsumerFix:     "stop reading it",
			ProviderFix:     "provide it",
		}, true
	case reason == model.ReasonPropertyOptionalInProviderRequiredInConsumer && onReturns:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" requires it, but "), breakreport.Name(provider), breakreport.Plain(" only sometimes provides it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" provides it only sometimes, but "), breakreport.Name(consumer), breakreport.Plain(" requires it")},
			ConsumerFix:     "handle its absence in the code, then mark it optional",
			ProviderFix:     "always provide it",
		}, true
	case reason == model.ReasonPropertyTypeMismatch && onReturns:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" reads it as "), breakreport.Code(consumerType), breakreport.Plain(", but "), breakreport.Name(provider), breakreport.Plain(" provides "), breakreport.Code(providerType)},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" provides it as "), breakreport.Code(providerType), breakreport.Plain(", but "), breakreport.Name(consumer), breakreport.Plain(" reads "), breakreport.Code(consumerType)},
			ConsumerFix:     "read it as " + providerType,
			ProviderFix:     "provide it as " + consumerType,
		}, true
	case reason == model.ReasonPropertyNullableInProviderNotNullableInConsumer && onReturns:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" doesn't accept null, but "), breakreport.Name(provider), breakreport.Plain(" may provide null")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" may provide null, but "), breakreport.Name(consumer), breakreport.Plain(" doesn't accept it")},
			ConsumerFix:     "handle null in the code, then mark it nullable",
			ProviderFix:     "stop providing null",
		}, true
	case reason == model.ReasonPropertyMemberMissingInProvider && onReturns:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" reads "), breakreport.Code(member), breakreport.Plain(", but "), breakreport.Name(provider), breakreport.Plain(" doesn't provide it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't provide "), breakreport.Code(member), breakreport.Plain(", but "), breakreport.Name(consumer), breakreport.Plain(" reads it")},
			ConsumerFix:     "stop reading " + member,
			ProviderFix:     "provide " + member,
		}, true
	case reason == model.ReasonPropertyMissingInProvider && onArguments:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" sends it, but "), breakreport.Name(provider), breakreport.Plain(" doesn't accept it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't accept it, but "), breakreport.Name(consumer), breakreport.Plain(" sends it")},
			ConsumerFix:     "stop sending it",
			ProviderFix:     "accept it",
		}, true
	case reason == model.ReasonPropertyMissingInConsumer && onArguments:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" doesn't send it, but "), breakreport.Name(provider), breakreport.Plain(" requires it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" requires it, but "), breakreport.Name(consumer), breakreport.Plain(" doesn't send it")},
			ConsumerFix:     "send it",
			ProviderFix:     "stop requiring it, then mark it optional",
		}, true
	case reason == model.ReasonPropertyOptionalInConsumerRequiredInProvider && onArguments:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" sends it only sometimes, but "), breakreport.Name(provider), breakreport.Plain(" requires it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" requires it, but "), breakreport.Name(consumer), breakreport.Plain(" sends it only sometimes")},
			ConsumerFix:     "always send it",
			ProviderFix:     "handle its absence in the code, then mark it optional",
		}, true
	case reason == model.ReasonPropertyTypeMismatch && onArguments:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" sends it as "), breakreport.Code(consumerType), breakreport.Plain(", but "), breakreport.Name(provider), breakreport.Plain(" expects "), breakreport.Code(providerType)},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" expects it as "), breakreport.Code(providerType), breakreport.Plain(", but "), breakreport.Name(consumer), breakreport.Plain(" sends "), breakreport.Code(consumerType)},
			ConsumerFix:     "send " + providerType,
			ProviderFix:     "accept " + consumerType,
		}, true
	case reason == model.ReasonPropertyNullableInConsumerNotNullableInProvider && onArguments:
		return breakreport.FieldSentences{
			ConsumerChecked: breakreport.Phrase{breakreport.Name(consumer), breakreport.Plain(" may send null, but "), breakreport.Name(provider), breakreport.Plain(" doesn't accept it")},
			ProviderChecked: breakreport.Phrase{breakreport.Name(provider), breakreport.Plain(" doesn't accept null, but "), breakreport.Name(consumer), breakreport.Plain(" may send it")},
			ConsumerFix:     "stop sending null",
			ProviderFix:     "handle null in the code, then mark it nullable",
		}, true
	case reason == model.ReasonPropertyMemberMissingInProvider && onArguments:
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

func quoted(text string) breakreport.Segment {
	return breakreport.Code(`"` + text + `"`)
}
