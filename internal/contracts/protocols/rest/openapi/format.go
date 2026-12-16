package openapi

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

// OpenAPIFormat reads an OpenAPI 3.0, 3.1 or 3.2 document as the provider's REST contract.
type OpenAPIFormat struct{}

func NewFormat() OpenAPIFormat {
	return OpenAPIFormat{}
}

func (this OpenAPIFormat) Extensions() []string {
	return nil
}

func (this OpenAPIFormat) ContentExtensions() []string {
	return []string{".json"}
}

func (this OpenAPIFormat) Recognizes(root map[string]any) bool {
	_, openapi := root["openapi"]
	_, swagger := root["swagger"]

	return openapi || swagger
}

func (this OpenAPIFormat) Expects() string {
	return "openapi: 3.x"
}

// One document per publish: with the files sorted by source, the first is the contract and every other one is refused.
func (this OpenAPIFormat) ToDeclarations(files []model.ContractFile, bidirekt protocol.Declarations) (protocol.Declarations, []violation.Violation, error) {
	sorted := slices.SortedFunc(slices.Values(files), func(a, b model.ContractFile) int {
		return strings.Compare(a.Source, b.Source)
	})
	first := sorted[0]

	var violations []violation.Violation
	for _, file := range sorted[1:] {
		violations = append(violations, documentDuplicate(file.Source, first.Source))
	}

	violations = append(violations, providesRestConflicts(bidirekt, first.Source)...)

	var openapi document
	if err := contract.DecodeDocument(first.Source, first.Content, &openapi); err != nil {
		return protocol.Declarations{}, nil, err
	}

	if refusal, refused := toVersionRefusal(first.Source, openapi); refused {
		return protocol.Declarations{}, violation.SortedByLocation(append(violations, refusal)), nil
	}

	declarations, conversionViolations := toDeclarations(first.Source, &openapi)
	violations = append(violations, conversionViolations...)

	if len(violations) > 0 {
		return protocol.Declarations{}, violation.SortedByLocation(violations), nil
	}

	return declarations, nil, nil
}

func providesRestConflicts(bidirekt protocol.Declarations, openapi string) []violation.Violation {
	var sources []string

	for _, declaration := range bidirekt.Resources {
		resource := declaration.Resource
		if resource.Protocol == restmodel.Protocol && resource.IsProvider() && !slices.Contains(sources, declaration.Source) {
			sources = append(sources, declaration.Source)
		}
	}

	violations := make([]violation.Violation, 0, len(sources))
	for _, source := range sources {
		violations = append(violations, providesRestConflict(source, openapi))
	}

	return violations
}

var supportedVersion = regexp.MustCompile(`^3(\.[0-2](\.[0-9]+)?)?$`)

func toVersionRefusal(source string, openapi document) (violation.Violation, bool) {
	if openapi.OpenAPI == nil {
		return swaggerUnsupported(source, toVersionText(openapi.Swagger)), true
	}

	version := toVersionText(openapi.OpenAPI)
	if !supportedVersion.MatchString(version) {
		return versionUnsupported(source, version), true
	}

	return violation.Violation{}, false
}

// An unquoted version is read as a number: 3 and 3.0 both read as 3.
func toVersionText(version any) string {
	switch written := version.(type) {
	case string:
		return written
	case float64:
		return strconv.FormatFloat(written, 'f', -1, 64)
	case uint64:
		return strconv.FormatFloat(float64(written), 'f', -1, 64)
	case int64:
		return strconv.FormatFloat(float64(written), 'f', -1, 64)
	default:
		return ""
	}
}
