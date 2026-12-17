package contractfiles_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/contractfiles"
	"github.com/bidirekt/bidirekt/internal/contracts/descriptor"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
)

type probeProtocol struct{}

func (this probeProtocol) Protocol() model.Protocol {
	return "probe"
}

func (this probeProtocol) Grammar() protocol.Grammar {
	block := descriptor.Object(descriptor.Fields{"tag": descriptor.String()})

	return protocol.Grammar{Provides: block, Consumes: block}
}

func (this probeProtocol) ToDeclarations(block protocol.Block) protocol.BlockDeclarations {
	if block.Document == nil {
		return protocol.BlockDeclarations{}
	}

	return protocol.BlockDeclarations{Extension: block.Document.Text("tag")}
}

func (this probeProtocol) MergeExtensions(pieces []protocol.ExtensionPiece) (any, []violation.Violation) {
	var values []string
	for _, piece := range pieces {
		values = append(values, piece.Value.(string))
	}

	return strings.Join(values, ","), nil
}

func (this probeProtocol) Rules() []protocol.Rule {
	return []protocol.Rule{func(declarations protocol.Declarations) []violation.Violation {
		extension, _ := declarations.Extensions["probe"].(string)

		var schemas []string
		for _, schema := range declarations.Schemas {
			schemas = append(schemas, schema.Namespace+":"+schema.Name)
		}

		return []violation.Violation{{ErrorCode: "probe.seen", Details: map[string]any{
			"formats":   strings.Join(declarations.Formats, ", "),
			"extension": extension,
			"schemas":   strings.Join(schemas, ", "),
		}}}
	}}
}

type probeFormat struct{}

func (this probeFormat) Extensions() []string {
	return []string{".probe"}
}

func (this probeFormat) ContentExtensions() []string {
	return nil
}

func (this probeFormat) Recognizes(map[string]any) bool {
	return false
}

func (this probeFormat) Expects() string {
	return ""
}

func (this probeFormat) ToDeclarations(files []model.ContractFile, bidirekt protocol.Declarations) (protocol.Declarations, []violation.Violation, error) {
	declarations := protocol.Declarations{
		Catalog:         map[string]contract.SchemasMap{"probe": {}},
		ExtensionPieces: map[string][]protocol.ExtensionPiece{},
		Formats:         []string{"probe"},
	}

	for _, file := range files {
		if file.Content == "broken" {
			return protocol.Declarations{}, nil, errors.New(file.Source + ": unreadable")
		}

		if file.Content == "tagged" && len(bidirekt.ExtensionPieces["probe"]) == 0 {
			return protocol.Declarations{}, nil, errors.New(file.Source + ": read without the YAML tag")
		}

		schema := contract.Schema{Type: "string"}
		declarations.Schemas = append(declarations.Schemas, protocol.SchemaDeclaration{Source: file.Source, Namespace: "probe", Name: file.Content, Schema: schema})
		declarations.Catalog["probe"][file.Content] = schema
		declarations.ExtensionPieces["probe"] = append(declarations.ExtensionPieces["probe"], protocol.ExtensionPiece{Source: file.Source, Value: file.Content})
	}

	return declarations, nil, nil
}

type documentFormat struct{}

func (this documentFormat) Extensions() []string {
	return nil
}

func (this documentFormat) ContentExtensions() []string {
	return []string{".json"}
}

func (this documentFormat) Recognizes(root map[string]any) bool {
	_, declared := root["document"]

	return declared
}

func (this documentFormat) Expects() string {
	return "document: 1"
}

func (this documentFormat) ToDeclarations(files []model.ContractFile, _ protocol.Declarations) (protocol.Declarations, []violation.Violation, error) {
	var violations []violation.Violation
	declarations := protocol.Declarations{Formats: []string{"document"}}

	for _, file := range files {
		root, err := contract.DecodeRoot(file.Source, file.Content)
		if err != nil {
			return protocol.Declarations{}, nil, err
		}

		if root["document"] != uint64(1) {
			violations = append(violations, violation.Violation{ErrorCode: "document.version_unsupported", Path: "document", Source: file.Source})

			continue
		}

		declarations.Schemas = append(declarations.Schemas, protocol.SchemaDeclaration{Source: file.Source, Namespace: "document", Name: "Document", Schema: contract.Schema{Type: "string"}})
	}

	if len(violations) > 0 {
		return protocol.Declarations{}, violations, nil
	}

	return declarations, nil, nil
}

var probeInterpreter = contractfiles.NewInterpreter(
	protocol.NewRegistry([]protocol.Protocol{restcontracts.New(), probeProtocol{}}),
	[]contractfiles.FileFormat{probeFormat{}},
)

var documentInterpreter = contractfiles.NewInterpreter(
	protocol.NewRegistry([]protocol.Protocol{restcontracts.New(), probeProtocol{}}),
	[]contractfiles.FileFormat{probeFormat{}, documentFormat{}},
)

const probeTagYAML = "contract: bidirekt\nprovides:\n  probe:\n    tag: Tagged\n"

func TestToViolations_FilesOfARegisteredFormat_AreReadByIt_AndJoinedWithTheYAMLBeforeTheRules(t *testing.T) {
	_, violations, readErr := probeInterpreter.ToViolations([]model.ContractFile{
		{Source: "api.yaml", Content: probeTagYAML},
		{Source: "Schema.PROBE", Content: "Scalar"},
	})

	require.NoError(t, readErr)
	assert.Equal(t, []violation.Violation{{ErrorCode: "probe.seen", Details: map[string]any{
		"formats":   "probe",
		"extension": "Scalar,Tagged",
		"schemas":   "probe:Scalar",
	}}}, violations)
}

func TestToViolations_AFormat_ReadsItsFilesByWhatTheYAMLDeclares(t *testing.T) {
	_, violations, readErr := probeInterpreter.ToViolations([]model.ContractFile{
		{Source: "api.yaml", Content: probeTagYAML},
		{Source: "schema.probe", Content: "tagged"},
	})

	require.NoError(t, readErr)
	assert.Equal(t, "Tagged,tagged", violations[0].Details["extension"])
}

func TestToViolations_YAMLShapeViolations_AreTheAnswerNextToAFormatFileThatReads(t *testing.T) {
	_, violations, readErr := probeInterpreter.ToViolations([]model.ContractFile{
		{Source: "api.yaml", Content: probeTagYAML},
		{Source: "other.yaml", Content: "contract: bidirekt\nprovides:\n  probe:\n    unknown: x\n"},
		{Source: "schema.probe", Content: "tagged"},
	})

	require.NoError(t, readErr)
	require.Len(t, violations, 1)
	assert.Equal(t, "other.yaml", violations[0].Source)
}

func TestToViolations_AFormatReadError_IsTheReadError(t *testing.T) {
	_, violations, readErr := probeInterpreter.ToViolations([]model.ContractFile{
		{Source: "api.yaml", Content: probeTagYAML},
		{Source: "schema.probe", Content: "broken"},
	})

	assert.EqualError(t, readErr, "schema.probe: unreadable")
	assert.Nil(t, violations)
}

func TestToViolations_YAMLShapeViolations_WinOverAFormatReadError(t *testing.T) {
	_, violations, readErr := probeInterpreter.ToViolations([]model.ContractFile{
		{Source: "api.yaml", Content: "contract: bidirekt\nprovides:\n  probe:\n    unknown: x\n"},
		{Source: "schema.probe", Content: "broken"},
	})

	require.NoError(t, readErr)
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "key.unknown", Path: "provides;probe;unknown", Source: "api.yaml", Details: map[string]any{"key": "unknown"}},
	}, violations)
}

func TestToViolations_YAMLShapeViolations_WinOverTheReadErrorOfAFormatFileThatNeedsThatYAML(t *testing.T) {
	_, violations, readErr := probeInterpreter.ToViolations([]model.ContractFile{
		{Source: "api.yaml", Content: "contract: bidirekt\nprovides:\n  probe:\n    tag: Tagged\n    unknown: x\n"},
		{Source: "schema.probe", Content: "tagged"},
	})

	require.NoError(t, readErr)
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "key.unknown", Path: "provides;probe;unknown", Source: "api.yaml", Details: map[string]any{"key": "unknown"}},
	}, violations)
}

func TestToViolations_UnsupportedFile_ListsTheExtensionOfEveryRegisteredFormat(t *testing.T) {
	_, _, readErr := probeInterpreter.ToViolations([]model.ContractFile{{Source: "notes.txt", Content: probeTagYAML}})

	assert.EqualError(t, readErr, "unsupported contract file: notes.txt (expected .yaml, .yml or .probe)")
}

func TestToViolations_UnsupportedFile_WithoutFormats_ListsTheYAMLExtensions(t *testing.T) {
	yamlOnly := contractfiles.NewInterpreter(protocol.NewRegistry([]protocol.Protocol{restcontracts.New()}), nil)

	_, _, readErr := yamlOnly.ToViolations([]model.ContractFile{{Source: "schema.probe", Content: "Scalar"}})

	assert.EqualError(t, readErr, "unsupported contract file: schema.probe (expected .yaml or .yml)")
}

func TestNewInterpreter_AnExtensionRegisteredTwice_Panics(t *testing.T) {
	assert.PanicsWithError(t, `contract file extension ".probe" is registered twice`, func() {
		contractfiles.NewInterpreter(protocol.NewRegistry(nil), []contractfiles.FileFormat{probeFormat{}, probeFormat{}})
	})
}

func TestToViolations_AYAMLFileAContentFormatRecognizes_IsReadByIt(t *testing.T) {
	_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{{Source: "document.yaml", Content: "document: 1\n"}})

	require.NoError(t, readErr)
	assert.Equal(t, []violation.Violation{{ErrorCode: "probe.seen", Details: map[string]any{
		"formats":   "document",
		"extension": "",
		"schemas":   "document:Document",
	}}}, violations)
}

func TestToViolations_AFileOfAContentExtension_IsReadByTheFormatThatRecognizesIt(t *testing.T) {
	_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{{Source: "document.json", Content: `{"document": 1}`}})

	require.NoError(t, readErr)
	assert.Equal(t, "document:Document", violations[0].Details["schemas"])
}

func TestToViolations_TheBidirektMarker_WinsOverAContentFormatsKey(t *testing.T) {
	_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{{Source: "api.yaml", Content: "contract: bidirekt\ndocument: 1\n"}})

	require.NoError(t, readErr)
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "key.unknown", Path: "document", Source: "api.yaml", Details: map[string]any{"key": "document"}},
	}, violations)
}

func TestToViolations_AFileNoFormatRecognizes_IsUnrecognized_ListingWhatEachContentFormatExpects(t *testing.T) {
	cases := map[string]model.ContractFile{
		"YAML without the marker":       {Source: "api.yaml", Content: "provides:\n  probe:\n    tag: Tagged\n"},
		"empty YAML":                    {Source: "api.yml", Content: "  \n"},
		"YAML whose root is a sequence": {Source: "api.yaml", Content: "- contract: bidirekt\n"},
		"JSON with the marker":          {Source: "api.json", Content: `{"contract": "bidirekt", "provides": {}}`},
		"JSON without the format's key": {Source: "api.json", Content: `{"provides": {}}`},
	}

	for name, file := range cases {
		_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{file})

		require.NoError(t, readErr, name)
		assert.Equal(t, []violation.Violation{{
			ErrorCode: "file.unrecognized",
			Source:    file.Source,
			Details:   map[string]any{"expected": []string{"document: 1"}},
		}}, violations, name)
	}
}

func TestToViolations_UnrecognizedFilesAndGrammarViolations_AreAnsweredTogetherBySource(t *testing.T) {
	_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{
		{Source: "c.yaml", Content: "provides: {}\n"},
		{Source: "a.yaml", Content: "contract: bidirekt\nprovides:\n  probe:\n    unknown: x\n"},
		{Source: "b.json", Content: `{"provides": {}}`},
		{Source: "d.yaml", Content: "document: 2\n"},
	})

	require.NoError(t, readErr)
	assert.Equal(t, []violation.Violation{
		{ErrorCode: "key.unknown", Path: "provides;probe;unknown", Source: "a.yaml", Details: map[string]any{"key": "unknown"}},
		{ErrorCode: "file.unrecognized", Source: "b.json", Details: map[string]any{"expected": []string{"document: 1"}}},
		{ErrorCode: "file.unrecognized", Source: "c.yaml", Details: map[string]any{"expected": []string{"document: 1"}}},
	}, violations)
}

func TestToViolations_AFormatsViolations_AreTheWholeAnswer(t *testing.T) {
	_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{
		{Source: "api.yaml", Content: probeTagYAML},
		{Source: "document.yaml", Content: "document: 2\n"},
	})

	require.NoError(t, readErr)
	assert.Equal(t, []violation.Violation{{ErrorCode: "document.version_unsupported", Path: "document", Source: "document.yaml"}}, violations)
}

func TestToViolations_Anchors_AreRefusedOnlyInBidirektFiles(t *testing.T) {
	anchored := "document: &version 1\nagain: *version\n"

	_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{{Source: "document.yaml", Content: anchored}})
	require.NoError(t, readErr)
	assert.Equal(t, "document:Document", violations[0].Details["schemas"])

	_, violations, readErr = documentInterpreter.ToViolations([]model.ContractFile{{Source: "api.yaml", Content: "tag: &tag Tagged\nagain: *tag\n"}})
	require.NoError(t, readErr)
	assert.Equal(t, "file.unrecognized", violations[0].ErrorCode)

	_, _, readErr = documentInterpreter.ToViolations([]model.ContractFile{{Source: "api.yaml", Content: "contract: bidirekt\nschemas:\n  Pet: &pet {type: string}\n  Toy: *pet\n"}})
	assert.EqualError(t, readErr, "malformed contract file: api.yaml: anchors and aliases are not supported")
}

func TestToViolations_MalformedJSON_IsAReadError(t *testing.T) {
	_, violations, readErr := documentInterpreter.ToViolations([]model.ContractFile{{Source: "document.json", Content: `{"document": `}})

	assert.ErrorContains(t, readErr, "malformed contract file: document.json: ")
	assert.Nil(t, violations)
}

func TestToViolations_UnsupportedFile_ListsTheContentExtensionsToo(t *testing.T) {
	_, _, readErr := documentInterpreter.ToViolations([]model.ContractFile{{Source: "notes.txt", Content: probeTagYAML}})

	assert.EqualError(t, readErr, "unsupported contract file: notes.txt (expected .yaml, .yml, .probe or .json)")
}

func TestNewInterpreter_AContentExtensionRegisteredTwice_Panics(t *testing.T) {
	assert.PanicsWithError(t, `contract file extension ".json" is registered twice`, func() {
		contractfiles.NewInterpreter(protocol.NewRegistry(nil), []contractfiles.FileFormat{documentFormat{}, documentFormat{}})
	})
}
