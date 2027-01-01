package rest

import (
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

type Plugin struct{}

func New() *Plugin {
	return &Plugin{}
}

func (this *Plugin) SchemaKeys() map[string][]breakreport.Phrase {
	return nil
}

func (this *Plugin) ToSentence(refused violation.Violation) (sentence breakreport.Phrase, known bool) {
	plain, escaped, write := breakreport.Plain, violationreport.Escaped, violationreport.Sentence
	detail := func(key string) string { return violationreport.Detail(refused, key) }
	pathAt := violationreport.At(refused.Path, "")

	switch refused.ErrorCode {
	case "endpoint.syntax":
		headline := write(plain("invalid endpoint "), escaped(detail("key")), endpointOwner(refused.Path, detail("key")))
		if suggestion := detail("suggestion"); suggestion != "" {
			return violationreport.Explained(headline, plain("write "), escaped(suggestion), plain(" ("+detail("error")+")")), true
		}
		return violationreport.Explained(headline, plain(detail("error"))), true
	case "status.out_of_range":
		return violationreport.Explained(
			write(plain("invalid status code "), escaped(detail("key")), violationreport.At(refused.Path, detail("key"))),
			plain(detail("error")),
		), true
	case "openapi.swagger_unsupported":
		return write(plain("Swagger " + detail("version") + " is not supported: convert it to OpenAPI 3.x")), true
	case "openapi.version_unsupported":
		return write(plain("OpenAPI " + detail("version") + " is not supported: use 3.0, 3.1 or 3.2")), true
	case "openapi.document_duplicate":
		return write(plain("a second OpenAPI document, the first is " + detail("declaredIn") + ": send one per publish")), true
	case "openapi.ref_external":
		return write(violationreport.Quoted("$ref: "+detail("ref")), plain(" points outside the document"), pathAt, plain(": bundle it first (redocly bundle)")), true
	case "openapi.ref_unresolved":
		return write(violationreport.Quoted("$ref: "+detail("ref")), plain(" points to nothing"), pathAt), true
	case "openapi.endpoint_segment":
		return write(plain("path "), escaped(detail("endpoint")), plain(" has segment "), escaped(detail("segment")), plain(", which is neither text nor a whole {parameter}")), true
	case "openapi.allof_conflict":
		types := strings.Join(violationreport.ListDetail(refused, "types"), " and ")
		if property := detail("property"); property != "" {
			return write(plain("allOf declares "), violationreport.Quoted(property), plain(" as "+types), pathAt), true
		}
		return write(plain("allOf declares "+types), pathAt), true
	case "openapi.allof_too_complex":
		return write(plain("allOf intersections grow without bound"), pathAt, plain(": simplify the recursive allOf")), true
	case "openapi.provides_rest_conflict":
		return write(plain("provides.rest conflicts with the OpenAPI " + detail("openapi") + ", which is this provider's REST contract")), true
	default:
		return nil, false
	}
}

func endpointOwner(path, key string) breakreport.Segment {
	owner, isRest := strings.CutSuffix(path, ";rest;"+key)
	service, isConsumes := strings.CutPrefix(owner, "consumes;")

	switch {
	case isRest && owner == "provides":
		return breakreport.Plain(" in provides")
	case isRest && isConsumes && service != "" && !strings.Contains(service, ";"):
		return breakreport.Plain(" in consumes " + service)
	default:
		return violationreport.At(path, key)
	}
}
