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

func (this probeFormat) ToDeclarations(files []model.ContractFile, bidirekt protocol.Declarations) (protocol.Declarations, error) {
	declarations := protocol.Declarations{
		Catalog:         map[string]contract.SchemasMap{"probe": {}},
		ExtensionPieces: map[string][]protocol.ExtensionPiece{},
		Formats:         []string{"probe"},
	}

	for _, file := range files {
		if file.Content == "broken" {
			return protocol.Declarations{}, errors.New(file.Source + ": unreadable")
		}

		if file.Content == "tagged" && len(bidirekt.ExtensionPieces["probe"]) == 0 {
			return protocol.Declarations{}, errors.New(file.Source + ": read without the YAML tag")
		}

		schema := contract.Schema{Type: "string"}
		declarations.Schemas = append(declarations.Schemas, protocol.SchemaDeclaration{Source: file.Source, Namespace: "probe", Name: file.Content, Schema: schema})
		declarations.Catalog["probe"][file.Content] = schema
		declarations.ExtensionPieces["probe"] = append(declarations.ExtensionPieces["probe"], protocol.ExtensionPiece{Source: file.Source, Value: file.Content})
	}

	return declarations, nil
}

var probeInterpreter = contractfiles.NewInterpreter(
	protocol.NewRegistry([]protocol.Protocol{restcontracts.New(), probeProtocol{}}),
	[]contractfiles.FileFormat{probeFormat{}},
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
