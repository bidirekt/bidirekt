package graphql

import (
	"cmp"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/lexer"
	"github.com/vektah/gqlparser/v2/parser"
)

// A @key whose definition, the user's own, lacks the fields argument has an empty field set.
func fieldsOf(directive *ast.Directive) *ast.Value {
	if fields := directive.Arguments.ForName("fields"); fields != nil {
		return fields.Value
	}

	return &ast.Value{Kind: ast.StringValue}
}

func toFieldSet(value *ast.Value) (ast.SelectionSet, bool) {
	if value.Kind != ast.StringValue && value.Kind != ast.BlockValue {
		return nil, false
	}

	return parseFieldSet(value.Raw)
}

// A field set selects fields only: a fragment or an inline fragment makes it invalid.
func parseFieldSet(fieldSet string) (ast.SelectionSet, bool) {
	selections, parsed := parseSelections(fieldSet)
	if !parsed || !onlyFields(selections) {
		return nil, false
	}

	return selections, true
}

// The field set of a @provides may also select through inline fragments.
func parseSelections(fieldSet string) (ast.SelectionSet, bool) {
	document, err := parser.ParseQuery(&ast.Source{Input: "{" + fieldSet + "}"})
	if err != nil || len(document.Operations) != 1 || len(document.Fragments) > 0 {
		return nil, false
	}

	return document.Operations[0].SelectionSet, true
}

func onlyFields(selections ast.SelectionSet) bool {
	for _, selection := range selections {
		field, isField := selection.(*ast.Field)
		if !isField {
			return false
		}

		if len(field.SelectionSet) > 0 && !onlyFields(field.SelectionSet) {
			return false
		}
	}

	return len(selections) > 0
}

// Commas are insignificant in GraphQL, so the field set is its tokens joined by single spaces; a punctuator token
// has no value, only its kind.
func toNormalizedFieldSet(fieldSet string) string {
	reader := lexer.New(&ast.Source{Input: fieldSet})

	var tokens []string
	for {
		token, err := reader.ReadToken()
		if err != nil || token.Kind == lexer.EOF {
			return strings.Join(tokens, " ")
		}

		tokens = append(tokens, cmp.Or(token.Value, token.Kind.String()))
	}
}
