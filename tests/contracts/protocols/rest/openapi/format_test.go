package openapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/protocols/rest/openapi"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

const formatPetsDocument = `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "204":
          description: none
`

func formatViolations(t *testing.T, files ...model.ContractFile) []violation.Violation {
	t.Helper()

	declarations, violations, err := openapi.NewFormat().ToDeclarations(files, protocol.Declarations{})
	require.NoError(t, err)
	assert.Empty(t, declarations.Resources)
	assert.Empty(t, declarations.Schemas)

	return violations
}

func formatResourceCount(t *testing.T, content string) int {
	t.Helper()

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: content}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	return len(declarations.Resources)
}

func TestOpenAPIFormat_IsRecognizedByItsRootKey_InJSONToo(t *testing.T) {
	format := openapi.NewFormat()

	assert.Empty(t, format.Extensions())
	assert.Equal(t, []string{".json"}, format.ContentExtensions())
	assert.Equal(t, "openapi: 3.x", format.Expects())
	assert.True(t, format.Recognizes(map[string]any{"openapi": "3.1.0"}))
	assert.True(t, format.Recognizes(map[string]any{"swagger": "2.0"}))
	assert.False(t, format.Recognizes(map[string]any{"contract": "bidirekt"}))
	assert.False(t, format.Recognizes(nil))
}

func TestToDeclarations_AnAliasBomb_IsRefusedBeforeConversion(t *testing.T) {
	var bomb strings.Builder
	bomb.WriteString("openapi: 3.1.0\ncomponents:\n  schemas:\n    L0: &l0 {type: string}\n")
	for level := 1; level <= 12; level++ {
		fmt.Fprintf(&bomb, "    L%d: &l%d {allOf: [%s]}\n", level, level, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*l%d, ", level-1), 10), ", "))
	}
	bomb.WriteString("paths:\n  /pets:\n    get:\n      responses:\n        \"200\":\n          content:\n            application/json:\n              schema: *l12\n")

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: bomb.String()}}, protocol.Declarations{})

	assert.EqualError(t, err, "malformed contract file: openapi.yaml: anchors and aliases are not supported")
	assert.Equal(t, protocol.Declarations{}, declarations)
	assert.Nil(t, violations)
}

func TestToDeclarations_Versions30To32_AreRead_WrittenAsTextOrAsANumber(t *testing.T) {
	for _, version := range []string{`"3.0.3"`, `3.0.3`, `"3.1.0"`, `"3.2.0"`, `3.0`, `3`, `3.1`, `3.2`, `"3.0"`} {
		content := "openapi: " + version + "\npaths:\n  /pets:\n    get:\n      responses:\n        \"204\": {}\n"

		assert.Equal(t, 1, formatResourceCount(t, content), version)
	}
}

func TestToDeclarations_AnotherOpenAPIVersion_IsRefused_WithTheVersionAsRead(t *testing.T) {
	versions := map[string]string{`"4.0.0"`: "4.0.0", `3.3`: "3.3", `2.5`: "2.5", `"3.10.0"`: "3.10.0", `"three"`: "three"}

	for written, read := range versions {
		violations := formatViolations(t, model.ContractFile{Source: "openapi.yaml", Content: "openapi: " + written + "\npaths: {}\n"})

		assert.Equal(t, []violation.Violation{{
			ErrorCode: "openapi.version_unsupported",
			Path:      "openapi",
			Source:    "openapi.yaml",
			Details:   map[string]any{"version": read},
		}}, violations, written)
	}
}

func TestToDeclarations_Swagger_IsRefused_WithItsVersion(t *testing.T) {
	violations := formatViolations(t, model.ContractFile{Source: "swagger.json", Content: `{"swagger": "2.0", "paths": {}}`})

	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.swagger_unsupported",
		Path:      "swagger",
		Source:    "swagger.json",
		Details:   map[string]any{"version": "2.0"},
	}}, violations)
}

func TestToDeclarations_EveryDocumentAfterTheFirstBySource_IsADuplicate(t *testing.T) {
	violations := formatViolations(t,
		model.ContractFile{Source: "c.yaml", Content: formatPetsDocument},
		model.ContractFile{Source: "a.json", Content: `{"openapi": "3.1.0", "paths": {}}`},
		model.ContractFile{Source: "b.yaml", Content: formatPetsDocument},
	)

	assert.Equal(t, []violation.Violation{
		{ErrorCode: "openapi.document_duplicate", Source: "b.yaml", Details: map[string]any{"declaredIn": "a.json"}},
		{ErrorCode: "openapi.document_duplicate", Source: "c.yaml", Details: map[string]any{"declaredIn": "a.json"}},
	}, violations)
}

func TestToDeclarations_AYAMLFileProvidingREST_ConflictsWithTheDocument(t *testing.T) {
	provided := func(source string, resourceProtocol model.Protocol, direction model.Direction) protocol.ResourceDeclaration {
		return protocol.NewResourceDeclaration(source, contract.NewResourcePath("provides;rest;/pets;get;responses;200"), model.Resource{
			Direction: direction,
			Protocol:  resourceProtocol,
			Body:      model.Output,
			Identity:  restmodel.Identity{Endpoint: "/pets", Method: "get", Status: "200"},
		}, model.YAMLNamespace, null.StringFrom("Pet"))
	}

	bidirekt := protocol.Declarations{Resources: []protocol.ResourceDeclaration{
		provided("rest.yaml", restmodel.Protocol, model.Provides),
		provided("rest.yaml", restmodel.Protocol, model.Provides),
		provided("web.yaml", restmodel.Protocol, model.Consumes),
		provided("graph.yaml", "graphql", model.Provides),
	}}

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: formatPetsDocument}}, bidirekt)

	require.NoError(t, err)
	assert.Empty(t, declarations.Resources)
	assert.Equal(t, []violation.Violation{{
		ErrorCode: "openapi.provides_rest_conflict",
		Path:      "provides;rest",
		Source:    "rest.yaml",
		Details:   map[string]any{"openapi": "openapi.yaml"},
	}}, violations)
}

func TestToDeclarations_YAMLConsumersAndGraphQLProviders_SitBesideTheDocument(t *testing.T) {
	consumed := protocol.NewResourceDeclaration("web.yaml", contract.NewResourcePath("consumes;api;rest;/pets;get;responses;200"), model.Resource{
		Direction:        model.Consumes,
		Protocol:         restmodel.Protocol,
		Body:             model.Output,
		Identity:         restmodel.Identity{Endpoint: "/pets", Method: "get", Status: "200"},
		ConsumedProvider: null.StringFrom("api"),
	}, model.YAMLNamespace, null.StringFrom("Pet"))

	declarations, violations, err := openapi.NewFormat().ToDeclarations(
		[]model.ContractFile{{Source: "openapi.yaml", Content: formatPetsDocument}},
		protocol.Declarations{Resources: []protocol.ResourceDeclaration{consumed}},
	)

	require.NoError(t, err)
	assert.Empty(t, violations)
	assert.Len(t, declarations.Resources, 1)
}

func TestToDeclarations_AMalformedDocument_IsAReadError(t *testing.T) {
	_, _, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: "openapi: 3.1.0\npaths: [1, 2]\n"}}, protocol.Declarations{})

	assert.ErrorContains(t, err, "malformed contract file: openapi.yaml: ")
}

func TestToDeclarations_RefsOutsideTheDocumentOrToNothing_AreRefusedWhereWritten(t *testing.T) {
	content := `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            application/json:
              schema:
                type: object
                properties:
                  owner: {$ref: 'owner.yaml#/Owner'}
                  ghost: {$ref: '#/components/schemas/Ghost'}
                  anchor: {$ref: '#owner'}
        "404": {$ref: '#/components/responses/Missing'}
    post:
      requestBody: {$ref: '#/components/schemas/Pet'}
      responses:
        "201": {}
  /owners: {$ref: 'https://example.com/paths.yaml#/owners'}
components:
  schemas:
    Pet: {type: object}
`

	violations := formatViolations(t, model.ContractFile{Source: "openapi.yaml", Content: content})

	location := "paths;/pets;get;responses;200;content;application/json;schema;properties;"
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "openapi.ref_external", Path: "paths;/owners", Source: "openapi.yaml", Details: map[string]any{"ref": "https://example.com/paths.yaml#/owners"}},
		{ErrorCode: "openapi.ref_unresolved", Path: location + "anchor", Source: "openapi.yaml", Details: map[string]any{"ref": "#owner"}},
		{ErrorCode: "openapi.ref_unresolved", Path: location + "ghost", Source: "openapi.yaml", Details: map[string]any{"ref": "#/components/schemas/Ghost"}},
		{ErrorCode: "openapi.ref_external", Path: location + "owner", Source: "openapi.yaml", Details: map[string]any{"ref": "owner.yaml#/Owner"}},
		{ErrorCode: "openapi.ref_unresolved", Path: "paths;/pets;get;responses;404", Source: "openapi.yaml", Details: map[string]any{"ref": "#/components/responses/Missing"}},
		{ErrorCode: "openapi.ref_unresolved", Path: "paths;/pets;post;requestBody", Source: "openapi.yaml", Details: map[string]any{"ref": "#/components/schemas/Pet"}},
	}, violations)
}

func TestToDeclarations_PointerEscapes_AreDecoded(t *testing.T) {
	content := `openapi: 3.1.0
paths:
  /pets:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/paths/~1animals~0all/get/responses/200/content/application~1json/schema'}
  /animals~all:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {type: string}
`

	assert.Equal(t, 2, formatResourceCount(t, content))
}

func TestToDeclarations_PercentEncodedPointerSegments_AreDecodedBeforeTheEscapes(t *testing.T) {
	content := `openapi: 3.1.0
paths:
  /owners:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/paths/~1pets~1%7BpetId%7D/get/responses/200/content/application~1json/schema'}
  /pets/{petId}:
    get:
      responses:
        "200":
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet%20Type'}
components:
  schemas:
    Pet Type: {type: string}
`

	declarations, violations, err := openapi.NewFormat().ToDeclarations([]model.ContractFile{{Source: "openapi.yaml", Content: content}}, protocol.Declarations{})
	require.NoError(t, err)
	require.Empty(t, violations)

	assert.Equal(t, []protocol.SchemaDeclaration{
		{Source: "openapi.yaml", Namespace: "openapi_response", Name: "GET /owners 200", Schema: contract.Schema{Ref: "paths//pets/{petId}/get/responses/200/content/application/json/schema"}},
		{Source: "openapi.yaml", Namespace: "openapi_response", Name: "paths//pets/{petId}/get/responses/200/content/application/json/schema", Schema: contract.Schema{Ref: "Pet Type"}},
		{Source: "openapi.yaml", Namespace: "openapi_response", Name: "Pet Type", Schema: contract.Schema{Type: model.StringType}},
	}, declarations.Schemas)
}
