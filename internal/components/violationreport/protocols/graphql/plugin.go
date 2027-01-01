package graphql

import (
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

type Plugin struct{}

func New() *Plugin {
	return &Plugin{}
}

func (this *Plugin) SchemaKeys() map[string][]breakreport.Phrase {
	return map[string][]breakreport.Phrase{"name": {{
		violationreport.Quoted("type: scalar"), breakreport.Plain(", "),
		violationreport.Quoted("type: object"), breakreport.Plain(" or "),
		violationreport.Quoted("type: enum"), breakreport.Plain(" (GraphQL contracts only)"),
	}}}
}

func (this *Plugin) ToSentence(refused violation.Violation) (sentence breakreport.Phrase, known bool) {
	plain, quoted, escaped := breakreport.Plain, violationreport.Quoted, violationreport.Escaped
	write, explained := violationreport.Sentence, violationreport.Explained
	detail := func(key string) string { return violationreport.Detail(refused, key) }
	pathAt := violationreport.At(refused.Path, "")
	typeAt := violationreport.At(refused.Path, "type")
	graphAt := violationreport.At(refused.Path, "graph")
	typenameAt := violationreport.At(refused.Path, "properties;__typename")

	switch refused.ErrorCode {
	case "schema.scalar_not_allowed":
		return write(plain("type "), quoted("scalar"), plain(" is only allowed in GraphQL contracts"), typeAt), true
	case "schema.arguments_not_allowed":
		return write(quoted("arguments"), plain(" is only allowed in GraphQL contracts"), violationreport.At(refused.Path, "arguments")), true
	case "schema.arguments_not_object":
		return argumentsNotObject(refused)
	case "schema.typename_not_allowed":
		return write(quoted("__typename"), plain(" is only allowed in GraphQL contracts"), typenameAt), true
	case "schema.typename_not_string_or_enum":
		return explained(
			write(quoted("__typename"), plain(" must be an enum or a string schema"), typenameAt, plain(": it is "+detail("type"))),
			plain("list the type names it reads in an enum's "), quoted("members"), plain(", or read any type name as a string"),
		), true
	case "schema.scalar_without_name":
		return write(plain("scalar schema without name"), pathAt), true
	case "returns.required":
		return write(plain("missing "), quoted("returns"), pathAt), true
	case "graph.without_schema":
		return explained(
			write(plain("graph "), escaped(detail("graph")), plain(" without a GraphQL schema"), graphAt),
			plain("pass its .graphql, .graphqls or .gql in the same command"),
		), true
	case "graph.name_taken":
		return explained(
			write(plain("graph name "), escaped(detail("graph")), plain(" is already a participant name"), graphAt),
			plain("pick another graph name"),
		), true
	case "graph.name_syntax":
		return explained(write(plain("invalid graph name "), escaped(detail("graph")), graphAt), plain(detail("error"))), true
	case "graph.conflict":
		return explained(
			write(plain("graph "), escaped(detail("graph")), plain(" conflicts with graph "), escaped(detail("declared")), plain(" declared in "+detail("declaredIn")), graphAt),
			plain("a contract belongs to one graph: declare the same name in every file"),
		), true
	case "member.inline_not_allowed":
		return write(plain("GraphQL has no unions of scalars: member "), escaped(detail("member")), plain(" needs a ref"), violationreport.MembersOwnerAt(refused.Path, detail("member"))), true
	case "schema.any_not_allowed":
		return write(quoted("type: any"), plain(" is not allowed in a schema GraphQL reaches"), typeAt), true
	case "operation.name_syntax":
		return explained(
			write(plain("invalid GraphQL field name "), escaped(detail("name")), violationreport.At(refused.Path, detail("name"))),
			plain("write the field name only; arguments go in "), quoted("arguments"),
		), true
	default:
		return nil, false
	}
}

func argumentsNotObject(refused violation.Violation) (sentence breakreport.Phrase, known bool) {
	plain, quoted := breakreport.Plain, violationreport.Quoted
	detail := func(key string) string { return violationreport.Detail(refused, key) }
	argumentsAt := violationreport.At(refused.Path, "arguments")

	switch detail("reason") {
	case "not_object":
		return violationreport.Sentence(quoted("arguments"), plain(" must name an object schema"), argumentsAt, plain(": "+detail("schema")+" is "+detail("type"))), true
	case "nullable":
		return violationreport.Sentence(quoted("arguments"), plain(" must name a non-nullable schema"), argumentsAt, plain(": "+detail("schema")+" is nullable")), true
	case "named":
		return violationreport.Explained(
			violationreport.Sentence(quoted("arguments"), plain(" must name a schema without "), quoted("name"), argumentsAt,
				plain(": "+detail("schema")+" names the GraphQL type "+detail("name"))),
			plain("a field's arguments are not a GraphQL type: remove its "), quoted("name"),
		), true
	default:
		return nil, false
	}
}
