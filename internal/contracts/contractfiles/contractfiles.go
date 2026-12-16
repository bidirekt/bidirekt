package contractfiles

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/descriptor"
	"github.com/bidirekt/bidirekt/internal/contracts/mapper/declarationmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/mapper/fragmentmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/validator"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
)

var bidirektExtensions = []string{".yaml", ".yml"}

const bidirektMarker = "bidirekt"

// FileFormat reads the contract files routed to it by what the Bidirekt files of the same contract declare: the files
// of its Extensions, and the .yaml, .yml or ContentExtensions files whose root it Recognizes. The error is a read
// error, answered as the file's own; violations come with no declarations. Its declarations list their schemas in
// Schemas only: the catalog is built when they are joined with the others.
type FileFormat interface {
	Extensions() []string
	ContentExtensions() []string
	Recognizes(root map[string]any) bool
	Expects() string
	ToDeclarations(files []model.ContractFile, bidirekt protocol.Declarations) (protocol.Declarations, []violation.Violation, error)
}

func HasBlankSource(files []model.ContractFile) bool {
	return slices.ContainsFunc(files, func(file model.ContractFile) bool {
		return strings.TrimSpace(file.Source) == ""
	})
}

type Interpreter struct {
	registry          *protocol.Registry
	formats           []FileFormat
	formatOf          map[string]FileFormat
	contentExtensions []string
	expected          []string
	unsupported       string
}

func NewInterpreter(registry *protocol.Registry, formats []FileFormat) *Interpreter {
	extensions := slices.Clone(bidirektExtensions)
	contentExtensions := slices.Clone(bidirektExtensions)
	formatOf := map[string]FileFormat{}
	expected := []string{}

	for _, format := range formats {
		for _, extension := range slices.Concat(format.Extensions(), format.ContentExtensions()) {
			if slices.Contains(extensions, extension) {
				panic(fmt.Errorf("contract file extension %q is registered twice", extension))
			}

			extensions = append(extensions, extension)
		}

		for _, extension := range format.Extensions() {
			formatOf[extension] = format
		}

		contentExtensions = append(contentExtensions, format.ContentExtensions()...)

		if format.Expects() != "" {
			expected = append(expected, format.Expects())
		}
	}

	return &Interpreter{
		registry:          registry,
		formats:           formats,
		formatOf:          formatOf,
		contentExtensions: contentExtensions,
		expected:          expected,
		unsupported:       strings.Join(extensions[:len(extensions)-1], ", ") + " or " + extensions[len(extensions)-1],
	}
}

func (this *Interpreter) ToUploadedContract(
	files []model.ContractFile,
	participant *model.Participant,
	version string,
) (uploadedContract *model.UploadedContract, violations []violation.Violation, readErr error, err error) {
	declarations, violations, readErr := this.toCheckedDeclarations(files)
	if readErr != nil || len(violations) > 0 {
		return nil, violations, readErr, nil
	}

	resources := declarationmapper.ToResourceModels(declarations)

	uploadedContract = model.NewUploadedContract(participant.ID, participant.Name, version, files)
	uploadedContract.Schemas = declarationmapper.ToSchemaModels(declarations)
	uploadedContract.Extensions = declarations.Extensions

	for _, resource := range resources {
		if err = uploadedContract.AddResource(&resource); err != nil {
			return nil, nil, nil, err
		}
	}

	return uploadedContract, nil, nil, nil
}

func (this *Interpreter) ToViolations(files []model.ContractFile) (extensions map[string]any, violations []violation.Violation, readErr error) {
	declarations, violations, readErr := this.toCheckedDeclarations(files)

	return declarations.Extensions, violations, readErr
}

// The violations of the classification and of the Bidirekt grammar win over a format's read error, since a format
// reads its files by what the Bidirekt files declare. A format's violations are the answer alone, so the validator never
// repeats them in Bidirekt terms.
func (this *Interpreter) toCheckedDeclarations(files []model.ContractFile) (protocol.Declarations, []violation.Violation, error) {
	fragments, formatFiles, unrecognized, readErr := this.toClassifiedFiles(files)
	if readErr != nil {
		return protocol.Declarations{}, nil, readErr
	}

	shapeViolations := unrecognized
	for _, fragment := range contract.SortedBySource(fragments) {
		shapeViolations = append(shapeViolations, descriptor.Validate(this.registry.Grammar(), fragment.Document, fragment.Source)...)
	}

	if len(shapeViolations) > 0 {
		return protocol.Declarations{}, sortedBySource(shapeViolations), nil
	}

	declarations := fragmentmapper.ToDeclarations(fragments, this.registry)

	var formatViolations []violation.Violation
	formatDeclarations := make([]protocol.Declarations, 0, len(this.formats))
	for _, format := range this.formats {
		if len(formatFiles[format]) == 0 {
			continue
		}

		read, violations, readErr := format.ToDeclarations(formatFiles[format], declarations)
		if readErr != nil {
			return protocol.Declarations{}, nil, readErr
		}

		formatViolations = append(formatViolations, violations...)
		formatDeclarations = append(formatDeclarations, read)
	}

	if len(formatViolations) > 0 {
		return protocol.Declarations{}, formatViolations, nil
	}

	for _, joined := range formatDeclarations {
		declarations = joinDeclarations(declarations, joined)
	}

	extensions, mergeViolations := this.registry.MergeExtensions(declarations.ExtensionPieces)
	declarations.Extensions = extensions

	violations := append(mergeViolations, validator.Validate(declarations, this.registry.Rules()...)...)

	return declarations, violation.SortedByLocation(violations), nil
}

// toClassifiedFiles decodes the Bidirekt files, groups the others by format and refuses the files no format recognizes,
// failing on the first unreadable file in request order.
func (this *Interpreter) toClassifiedFiles(files []model.ContractFile) (
	fragments []contract.Fragment,
	formatFiles map[FileFormat][]model.ContractFile,
	unrecognized []violation.Violation,
	readErr error,
) {
	formatFiles = map[FileFormat][]model.ContractFile{}

	for _, file := range files {
		extension := strings.ToLower(filepath.Ext(file.Source))

		if format, routed := this.formatOf[extension]; routed {
			formatFiles[format] = append(formatFiles[format], file)

			continue
		}

		if !slices.Contains(this.contentExtensions, extension) {
			return nil, nil, nil, fmt.Errorf("unsupported contract file: %s (expected %s)", file.Source, this.unsupported)
		}

		root, err := contract.DecodeRoot(file.Source, file.Content)
		if err != nil {
			return nil, nil, nil, err
		}

		if slices.Contains(bidirektExtensions, extension) && root["contract"] == bidirektMarker {
			fragment, err := contract.DecodeFragment(file.Source, file.Content)
			if err != nil {
				return nil, nil, nil, err
			}

			fragments = append(fragments, fragment)

			continue
		}

		if format, recognized := this.recognizer(extension, root); recognized {
			formatFiles[format] = append(formatFiles[format], file)

			continue
		}

		unrecognized = append(unrecognized, violation.Violation{
			ErrorCode: "file.unrecognized",
			Source:    file.Source,
			Details:   map[string]any{"expected": this.expected},
		})
	}

	return fragments, formatFiles, unrecognized, nil
}

func (this *Interpreter) recognizer(extension string, root map[string]any) (FileFormat, bool) {
	for _, format := range this.formats {
		reads := slices.Contains(bidirektExtensions, extension) || slices.Contains(format.ContentExtensions(), extension)
		if reads && format.Recognizes(root) {
			return format, true
		}
	}

	return nil, false
}

func sortedBySource(violations []violation.Violation) []violation.Violation {
	sorted := slices.Clone(violations)

	slices.SortStableFunc(sorted, func(a, b violation.Violation) int {
		return strings.Compare(a.Source, b.Source)
	})

	return sorted
}

func joinDeclarations(declarations, joined protocol.Declarations) protocol.Declarations {
	declarations.Resources = append(declarations.Resources, joined.Resources...)
	declarations.Formats = append(declarations.Formats, joined.Formats...)

	for _, schema := range joined.Schemas {
		declarations.AddSchema(schema)
	}

	for name, pieces := range joined.ExtensionPieces {
		for _, piece := range pieces {
			declarations.AddExtensionPiece(name, piece)
		}
	}

	return declarations
}
