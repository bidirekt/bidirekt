package violationreport

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

type Reporter struct {
	protocols []ProtocolSentences
}

func NewReporter(protocols []ProtocolSentences) *Reporter {
	return &Reporter{protocols: protocols}
}

func (this *Reporter) ToSentence(refused violation.Violation) breakreport.Phrase {
	if sentence, known := this.toCoreSentence(refused); known {
		return sentence
	}

	for _, protocol := range this.protocols {
		if sentence, known := protocol.ToSentence(refused); known {
			return sentence
		}
	}

	return toRawLine(refused)
}

func (this *Reporter) toCoreSentence(refused violation.Violation) (sentence breakreport.Phrase, known bool) {
	plain := breakreport.Plain
	detail := func(key string) string { return Detail(refused, key) }
	pathAt := At(refused.Path, "")

	switch refused.ErrorCode {
	case "key.unknown":
		return Sentence(plain("unknown key "), Escaped(detail("key")), At(refused.Path, detail("key"))), true
	case "value.invalid_kind":
		return Sentence(plain("unexpected "+detail("got")), pathAt, plain(", expected "+detail("expected"))), true
	case "service.name_syntax":
		return invalidName("service name", refused), true
	case "property.name_syntax":
		return invalidName("property name", refused), true
	case "schema.name_syntax":
		return invalidName("schema name", refused), true
	case "schema.description_syntax":
		return Explained(Sentence(plain("invalid description "), Escaped(detail("value")), At(refused.Path, "description")), plain(detail("error"))), true
	case "schema.invalid_type":
		return invalidType(refused), true
	case "schema.array_without_items":
		return Sentence(plain("array schema without items"), pathAt), true
	case "schema.map_without_values":
		return Sentence(plain("map schema without values"), pathAt), true
	case "schema.object_without_properties":
		return Explained(Sentence(plain("object schema without properties"), pathAt),
			plain("declare the keys you read, or use "), Quoted("type: map"), plain(" with "), Quoted("values"), plain(" if the keys vary")), true
	case "schema.key_not_allowed":
		return this.keyNotAllowed(refused)
	case "schema.optional_not_allowed":
		return optionalNotAllowed(refused)
	case "file.unrecognized":
		return Sentence(plain("not a contract file: expected contract: bidirekt or one of " + strings.Join(ListDetail(refused, "expected"), ", "))), true
	case "resource.duplicate":
		return duplicateResource(refused), true
	case "resource.type_conflict":
		return typeConflict(refused), true
	case "schema.duplicate":
		if detail("declaredIn") == refused.Source {
			return Sentence(plain("duplicate schema "), Escaped(detail("schema")), plain(", declared twice")), true
		}
		return Sentence(plain("duplicate schema "), Escaped(detail("schema")), plain(", also declared in "+detail("declaredIn"))), true
	case "schema.unresolved_name":
		return Sentence(plain("unresolved schema "), Escaped(detail("schema")), plain(" referenced by "+detail("resource"))), true
	case "schema.unresolved_ref":
		return Sentence(plain("unresolved ref "), Escaped(detail("schema")), plain(" in "+detail("property"))), true
	case "schema.ref_cycle":
		cycle := ListDetail(refused, "schemas")
		if len(cycle) == 0 {
			return nil, false
		}
		closed := strings.Join(slices.Concat(cycle, cycle[:1]), " → ")
		return Sentence(plain("schema "), Escaped(cycle[0]), plain(" only refers to itself through ref ("+closed+"): give one of them a type")), true
	case "members.required":
		if detail("type") == "union" {
			return Sentence(Quoted("type: union"), plain(" needs "), Quoted("members"), pathAt, plain(": map each key to a ref or an inline primitive")), true
		}
		return Sentence(Quoted("type: enum"), plain(" needs "), Quoted("members"), pathAt, plain(": list its values")), true
	case "members.empty":
		entry := "value"
		if detail("type") == "union" {
			entry = "member"
		}
		return Sentence(Quoted("members"), plain(" is empty"), At(refused.Path, "members"), plain(": list at least one "+entry)), true
	case "members.duplicate":
		return Sentence(plain("value "), Escaped(detail("value")), plain(" is repeated in "), Quoted("members"), MembersOwnerAt(refused.Path, lastSegment(refused.Path))), true
	case "members.not_text":
		return Sentence(plain("each value in "), Quoted("members"), plain(" must be non-empty text"), MembersOwnerAt(refused.Path, lastSegment(refused.Path))), true
	case "member.ref_required":
		return Sentence(plain("member "), Escaped(detail("member")), plain(" needs a "), Quoted("ref"), plain(" to a schema"), MembersOwnerAt(refused.Path, detail("member"))), true
	case "member.inline_not_primitive":
		return Sentence(plain("member "), Escaped(detail("member")), plain(" is written inline as "+detail("type")), MembersOwnerAt(refused.Path, detail("member")),
			plain(": only string, integer, float, number or boolean can be, use ref")), true
	case "member.key_not_type":
		return Sentence(plain("inline member "), Escaped(detail("member")), plain(" must be named after its type, "), Escaped(detail("type")), MembersOwnerAt(refused.Path, detail("member"))), true
	case "member.name_syntax":
		return Sentence(plain("member key "), Escaped(detail("key")), plain(" "+detail("error")), MembersOwnerAt(refused.Path, detail("key"))), true
	default:
		return nil, false
	}
}

func invalidName(kind string, refused violation.Violation) breakreport.Phrase {
	key := Detail(refused, "key")

	return Explained(
		Sentence(breakreport.Plain("invalid "+kind+" "), Escaped(key), At(refused.Path, key)),
		breakreport.Plain(Detail(refused, "error")),
	)
}

func invalidType(refused violation.Violation) breakreport.Phrase {
	typeAt := At(refused.Path, "type")
	headline := Sentence(breakreport.Plain("missing "), Quoted("type"), typeAt)
	if value := Detail(refused, "value"); value != "" {
		headline = Sentence(breakreport.Plain("invalid value "), Escaped(value), breakreport.Plain(" for "), Quoted("type"), typeAt)
	}

	return Explained(headline, breakreport.Plain("expected one of: "+Detail(refused, "allowed")))
}

func (this *Reporter) keyNotAllowed(refused violation.Violation) (sentence breakreport.Phrase, known bool) {
	key, schemaType, pathAt := Detail(refused, "key"), Detail(refused, "type"), At(refused.Path, "")
	if schemaType == "ref" {
		return Sentence(Escaped(key), breakreport.Plain(" is not allowed beside "), Quoted("ref"), pathAt), true
	}

	rightTypes := this.typesOwning(key, schemaType)
	if len(rightTypes) == 0 {
		return nil, false
	}

	hint := breakreport.Phrase{breakreport.Plain("use it with ")}
	for index, rightType := range rightTypes {
		if index > 0 {
			hint = append(hint, breakreport.Plain(" or "))
		}
		hint = append(hint, rightType...)
	}

	return Explained(Sentence(Escaped(key), breakreport.Plain(" is not allowed on "+withArticle(schemaType)+" schema"), pathAt), hint...), true
}

var typesOwningKey = map[string][]breakreport.Phrase{
	"properties": {{Quoted("type: object")}, {Quoted("type: union")}},
	"items":      {{Quoted("type: array")}},
	"values":     {{Quoted("type: map")}},
	"members":    {{Quoted("type: enum")}, {Quoted("type: union")}},
}

func (this *Reporter) typesOwning(key, refusedType string) []breakreport.Phrase {
	types := slices.Clone(typesOwningKey[key])
	for _, protocol := range this.protocols {
		types = append(types, protocol.SchemaKeys()[key]...)
	}

	refused := Quoted("type: " + refusedType).Text

	return slices.DeleteFunc(types, func(owner breakreport.Phrase) bool { return owner.String() == refused })
}

func optionalNotAllowed(refused violation.Violation) (sentence breakreport.Phrase, known bool) {
	plain := breakreport.Plain
	pathAt := At(refused.Path, "")

	switch Detail(refused, "position") {
	case "items":
		return Explained(Sentence(Quoted("optional"), plain(" is not allowed on array items"), pathAt),
			plain("mark the property that holds the array optional, or use "), Quoted("nullable: true"), plain(" for an item that may be null")), true
	case "values":
		return Explained(Sentence(Quoted("optional"), plain(" is not allowed on map values"), pathAt),
			plain("mark the property that holds the map optional, or use "), Quoted("nullable: true"), plain(" for a value that may be null")), true
	case "schema":
		return Explained(Sentence(Quoted("optional"), plain(" is not allowed on a schema"), pathAt),
			plain("mark optional the property that uses it, beside its "), Quoted("ref")), true
	default:
		return nil, false
	}
}

func duplicateResource(refused violation.Violation) breakreport.Phrase {
	plain := breakreport.Plain
	resource, declaredIn, declaredAt := Escaped(Detail(refused, "resource")), Detail(refused, "declaredIn"), Detail(refused, "declaredAt")
	pathAt := At(refused.Path, "")

	switch {
	case declaredIn == refused.Source && declaredAt == "":
		return Sentence(plain("duplicate resource "), resource, plain(", declared twice"))
	case declaredIn == refused.Source:
		return Sentence(plain("duplicate resource "), resource, plain(", declared"), pathAt, plain(" and"), At(declaredAt, ""))
	default:
		return Sentence(plain("duplicate resource "), resource, pathAt, plain(", also declared in "+declaredIn), At(declaredAt, ""))
	}
}

func typeConflict(refused violation.Violation) breakreport.Phrase {
	detail := func(key string) string { return Detail(refused, key) }
	conflicting, here, there := "type", detail("type"), detail("declaredType")

	switch {
	case detail("values") != "":
		conflicting, here, there = "values", "["+detail("values")+"]", "["+detail("declaredValues")+"]"
	case detail("arguments") != "" || detail("declaredArguments") != "":
		conflicting, here, there = "arguments", cmp.Or(detail("arguments"), "none"), cmp.Or(detail("declaredArguments"), "none")
	}

	return Sentence(
		breakreport.Plain("conflicting "+conflicting+" for property "),
		Quoted(detail("property")),
		breakreport.Plain(" of "+detail("resource")+": "+here+" here, "+there+" in "+detail("declaredIn")),
	)
}

func lastSegment(path string) string {
	return path[strings.LastIndex(path, ";")+1:]
}

func withArticle(schemaType string) string {
	// "union" starts with a vowel letter but not a vowel sound.
	if strings.IndexAny(schemaType, "aeio") == 0 {
		return "an " + schemaType
	}

	return "a " + schemaType
}

func toRawLine(refused violation.Violation) breakreport.Phrase {
	code := breakreport.Plain(refused.ErrorCode)
	if len(refused.Details) == 0 {
		return Sentence(code, At(refused.Path, ""))
	}

	pairs := make([]string, 0, len(refused.Details))
	for _, key := range slices.Sorted(maps.Keys(refused.Details)) {
		value := fmt.Sprint(refused.Details[key])
		if list := ListDetail(refused, key); list != nil {
			value = "[" + strings.Join(list, ", ") + "]"
		}
		pairs = append(pairs, key+": "+value)
	}

	return Sentence(code, At(refused.Path, ""), breakreport.Plain(" ("+strings.Join(pairs, ", ")+")"))
}
