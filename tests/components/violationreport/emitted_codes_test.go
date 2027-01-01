package violationreport_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

const brokerSource = "../../../internal"

var violationCode = regexp.MustCompile(`^[a-z]+\.[a-z0-9_]+$`)

// The codes whose sentence depends on their details; any other one has a sentence without them.
var detailsOfCode = map[string]map[string]any{
	"schema.key_not_allowed":      {"key": "items", "type": "string"},
	"schema.optional_not_allowed": {"position": "items"},
	"schema.ref_cycle":            {"schemas": []string{"Pet"}},
	"schema.arguments_not_object": {"reason": "nullable"},
}

func TestToSentence_EveryCodeTheBrokerEmitsHasASentence(t *testing.T) {
	codes := emittedCodes(t)
	require.Contains(t, codes, "key.unknown")
	require.Contains(t, codes, "endpoint.syntax")
	require.Contains(t, codes, "graph.name_taken")

	reporter := violationreport.NewReporter([]violationreport.ProtocolSentences{internal.RESTModule().Violations, internal.GraphQLModule().Violations})

	for _, code := range codes {
		sentence := reporter.ToSentence(violation.Violation{ErrorCode: code, Path: "schemas;Pet", Details: detailsOfCode[code]}).String()

		assert.False(t, strings.HasPrefix(sentence, code), "%s has no sentence, only the raw line %q", code, sentence)
	}
}

// emittedCodes reads the source: what an ErrorCode or the Code of a Refusal is set to, and, since the engine also
// passes codes as arguments, every text of internal/contracts written like one.
func emittedCodes(t *testing.T) []string {
	t.Helper()

	codes := map[string]bool{}
	files := token.NewFileSet()

	require.NoError(t, filepath.WalkDir(brokerSource, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}

		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}

		inEngine := strings.HasPrefix(filepath.ToSlash(path), brokerSource+"/contracts/")

		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.BasicLit:
				if text, isText := literalText(node); inEngine && isText && violationCode.MatchString(text) {
					codes[text] = true
				}
			case *ast.CompositeLit:
				for _, value := range codeValues(node) {
					if text, isText := literalText(value); isText {
						codes[text] = true
						continue
					}

					assert.True(t, inEngine && isReference(value), "%s: write the code as text, so this test finds it", files.Position(value.Pos()))
				}
			}

			return true
		})

		return nil
	}))

	return slices.Sorted(maps.Keys(codes))
}

func codeValues(literal *ast.CompositeLit) []ast.Expr {
	var values []ast.Expr
	for _, element := range literal.Elts {
		field, isField := element.(*ast.KeyValueExpr)
		if !isField {
			continue
		}

		name, _ := field.Key.(*ast.Ident)
		if name != nil && (name.Name == "ErrorCode" || (name.Name == "Code" && isRefusal(literal.Type))) {
			values = append(values, field.Value)
		}
	}

	return values
}

func isRefusal(literalType ast.Expr) bool {
	if selector, isSelector := literalType.(*ast.SelectorExpr); isSelector {
		return selector.Sel.Name == "Refusal"
	}

	name, isName := literalType.(*ast.Ident)

	return isName && name.Name == "Refusal"
}

func isReference(value ast.Expr) bool {
	switch value.(type) {
	case *ast.Ident, *ast.SelectorExpr:
		return true
	default:
		return false
	}
}

func literalText(expression ast.Expr) (string, bool) {
	literal, isLiteral := expression.(*ast.BasicLit)
	if !isLiteral || literal.Kind != token.STRING {
		return "", false
	}

	text, err := strconv.Unquote(literal.Value)

	return text, err == nil
}
