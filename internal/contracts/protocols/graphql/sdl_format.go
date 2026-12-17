package graphql

import (
	"fmt"
	"slices"

	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/lexer"
	"github.com/vektah/gqlparser/v2/parser"

	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

const formatName = "graphql"

type SDLFormat struct{}

func NewSDLFormat() SDLFormat {
	return SDLFormat{}
}

func (this SDLFormat) Extensions() []string {
	return []string{".graphql", ".graphqls", ".gql"}
}

func (this SDLFormat) ContentExtensions() []string {
	return nil
}

func (this SDLFormat) Recognizes(map[string]any) bool {
	return false
}

func (this SDLFormat) Expects() string {
	return ""
}

// All the files are one schema: a type defined in one file may be used or extended in another. An extension of a type
// no file defines is its definition, as gqlparser reads it.
func (this SDLFormat) ToDeclarations(files []model.ContractFile, bidirekt protocol.Declarations) (protocol.Declarations, []violation.Violation, error) {
	sources := make([]*ast.Source, 0, len(files))

	for _, file := range files {
		source := &ast.Source{Name: file.Source, Input: file.Content}
		if err := refuseClientOperations(source); err != nil {
			return protocol.Declarations{}, nil, err
		}

		sources = append(sources, source)
	}

	inGraph := declaresGraph(bidirekt)

	federation, err := toFederation(sources, inGraph)
	if err != nil {
		return protocol.Declarations{}, nil, err
	}

	schema, err := gqlparser.LoadSchema(withDefinitions(sources, federation.definitions)...)
	if err != nil {
		return protocol.Declarations{}, nil, err
	}

	return toDeclarations(schema, federation), nil, nil
}

func declaresGraph(bidirekt protocol.Declarations) bool {
	return slices.ContainsFunc(bidirekt.ExtensionPieces[graphqlmodel.Protocol.String()], func(piece protocol.ExtensionPiece) bool {
		extension, _ := piece.Value.(graphqlmodel.Extension)

		return extension.Graph != ""
	})
}

var executableKeywords = []string{"query", "mutation", "subscription", "fragment"}

func refuseClientOperations(source *ast.Source) error {
	if !startsWithExecutableDefinition(source) {
		return nil
	}

	if _, err := parser.ParseQuery(source); err != nil {
		return fmt.Errorf("%w in client operations; publish expects the GraphQL schema", err)
	}

	return fmt.Errorf("%s: holds client operations; publish expects the GraphQL schema", source.Name)
}

func startsWithExecutableDefinition(source *ast.Source) bool {
	scanner := lexer.New(source)

	token := readTokenSkippingComments(&scanner)
	if isDescription(token) {
		token = readTokenSkippingComments(&scanner)
	}

	return token.Kind == lexer.BraceL || token.Kind == lexer.Name && slices.Contains(executableKeywords, token.Value)
}

func readTokenSkippingComments(scanner *lexer.Lexer) lexer.Token {
	for {
		token, err := scanner.ReadToken()
		if err != nil {
			return lexer.Token{Kind: lexer.Invalid}
		}

		if token.Kind != lexer.Comment {
			return token
		}
	}
}

func isDescription(token lexer.Token) bool {
	return token.Kind == lexer.String || token.Kind == lexer.BlockString
}

func withDefinitions(sources []*ast.Source, definitions *ast.Source) []*ast.Source {
	if definitions == nil {
		return sources
	}

	return append([]*ast.Source{definitions}, sources...)
}
