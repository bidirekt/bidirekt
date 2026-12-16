package contract

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

func DecodeFragment(source, content string) (Fragment, error) {
	body, err := parseBody(source, content)
	if err != nil {
		return Fragment{}, err
	}

	decoded := Fragment{Source: source}
	if body == nil {
		return decoded, nil
	}

	if usesAnchors(body) {
		return Fragment{}, malformedContractFile(source, errors.New("anchors and aliases are not supported"))
	}

	keepKeysAsWritten(body)

	if err := yaml.NodeToValue(body, &decoded.Document); err != nil {
		return Fragment{}, malformedContractFile(source, err)
	}

	return decoded, nil
}

// DecodeRoot reads the root of a file of any format, so it takes anchors and aliases.
func DecodeRoot(source, content string) (map[string]any, error) {
	var document any
	if err := DecodeDocument(source, content, &document); err != nil {
		return nil, err
	}

	root, _ := document.(map[string]any)

	return root, nil
}

// DecodeDocument reads a file of any format into document, taking anchors and aliases; an empty file leaves it as it is.
func DecodeDocument(source, content string, document any) error {
	body, err := parseBody(source, content)
	if err != nil || body == nil {
		return err
	}

	keepKeysAsWritten(body)

	if err := yaml.NodeToValue(body, document); err != nil {
		return malformedContractFile(source, err)
	}

	return nil
}

func parseBody(source, content string) (ast.Node, error) {
	trimmed := bytes.TrimSpace([]byte(strings.TrimPrefix(content, "\ufeff")))
	if len(trimmed) == 0 {
		return nil, nil
	}

	file, err := parser.ParseBytes(trimmed, 0)
	if err != nil {
		return nil, malformedContractFile(source, err)
	}

	if len(file.Docs) > 1 {
		return nil, malformedContractFile(source, errors.New("multiple documents are not supported"))
	}

	if len(file.Docs) == 0 {
		return nil, nil
	}

	return file.Docs[0].Body, nil
}

func malformedContractFile(source string, err error) error {
	return fmt.Errorf("malformed contract file: %s: %v", source, err)
}

type anchorFinder struct {
	found bool
}

func (this *anchorFinder) Visit(node ast.Node) ast.Visitor {
	switch node.(type) {
	case *ast.AnchorNode, *ast.AliasNode:
		this.found = true

		return nil
	}

	return this
}

func usesAnchors(body ast.Node) bool {
	finder := &anchorFinder{}
	ast.Walk(finder, body)

	return finder.found
}

// YAML reads an unquoted numeric key as a number, so 0200 would become 128.
type keyRespeller struct{}

func (this keyRespeller) Visit(node ast.Node) ast.Visitor {
	if mapping, isMapping := node.(*ast.MappingValueNode); isMapping {
		switch mapping.Key.(type) {
		case *ast.IntegerNode, *ast.FloatNode:
			mapping.Key = ast.String(mapping.Key.GetToken())
		}
	}

	return this
}

func keepKeysAsWritten(body ast.Node) {
	ast.Walk(keyRespeller{}, body)
}
