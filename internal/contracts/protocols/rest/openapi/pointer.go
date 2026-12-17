package openapi

import (
	"net/url"
	"strconv"
	"strings"
)

// toPointerSegments reads a local $ref (#/...) as its JSON pointer segments, percent-decoded as a URI fragment and then
// ~1 and ~0 decoded; a segment that does not percent-decode points nowhere.
func toPointerSegments(ref string) ([]string, bool) {
	pointer, isLocal := strings.CutPrefix(ref, "#/")
	if !isLocal {
		return nil, false
	}

	segments := strings.Split(pointer, "/")
	for index, segment := range segments {
		unescaped, err := url.PathUnescape(segment)
		if err != nil {
			return nil, false
		}

		segments[index] = strings.NewReplacer("~1", "/", "~0", "~").Replace(unescaped)
	}

	return segments, true
}

func isExternal(ref string) bool {
	return !strings.HasPrefix(ref, "#")
}

// toComponentName is the name of the component schema a $ref points at, or false when it points elsewhere.
func toComponentName(ref string) (string, bool) {
	segments, isLocal := toPointerSegments(ref)
	if !isLocal || len(segments) != 3 || segments[0] != "components" || segments[1] != "schemas" {
		return "", false
	}

	return segments[2], true
}

// toDeepPointerName is a pointer below a component named after its decoded segments past #/components/schemas/, and
// any other pointer after its decoded segments past #/.
func toDeepPointerName(ref string) string {
	segments, _ := toPointerSegments(ref)
	if len(segments) > 2 && segments[0] == "components" && segments[1] == "schemas" {
		segments = segments[2:]
	}

	return strings.Join(segments, "/")
}

func (this *document) lookup(segments []string) (any, bool) {
	var node any = this

	for _, segment := range segments {
		child, found := childOf(node, segment)
		if !found {
			return nil, false
		}

		node = child
	}

	return node, true
}

func childOf(node any, segment string) (any, bool) {
	switch parent := node.(type) {
	case *document:
		switch segment {
		case "paths":
			return parent.Paths, true
		case "components":
			return &parent.Components, true
		}
	case *components:
		switch segment {
		case "schemas":
			return parent.Schemas, true
		case "responses":
			return parent.Responses, true
		case "requestBodies":
			return parent.RequestBodies, true
		case "pathItems":
			return parent.PathItems, true
		}
	case map[string]*pathItem:
		return entry(parent, segment)
	case map[string]*schema:
		return entry(parent, segment)
	case map[string]*response:
		return entry(parent, segment)
	case map[string]*requestBody:
		return entry(parent, segment)
	case map[string]*mediaType:
		return entry(parent, segment)
	case *pathItem:
		return present(parent.operation(segment))
	case *operation:
		return operationChild(parent, segment)
	case *requestBody:
		if segment == "content" {
			return parent.Content, true
		}
	case *response:
		if segment == "content" {
			return parent.Content, true
		}
	case *mediaType:
		if segment == "schema" {
			return present(parent.Schema)
		}
	case *schema:
		return schemaChild(parent, segment)
	case []*schema:
		index, err := strconv.Atoi(segment)
		if err == nil && index >= 0 && index < len(parent) {
			return present(parent[index])
		}
	}

	return nil, false
}

func operationChild(parent *operation, segment string) (any, bool) {
	switch segment {
	case "requestBody":
		return present(parent.RequestBody)
	case "responses":
		return parent.Responses, true
	default:
		return nil, false
	}
}

func schemaChild(parent *schema, segment string) (any, bool) {
	switch segment {
	case "properties":
		return parent.Properties, true
	case "items":
		return present(parent.Items)
	case "additionalProperties":
		return present(parent.AdditionalProperties)
	case "allOf":
		return parent.AllOf, true
	case "oneOf":
		return parent.OneOf, true
	case "anyOf":
		return parent.AnyOf, true
	default:
		return nil, false
	}
}

func entry[T any](entries map[string]*T, key string) (any, bool) {
	return present(entries[key])
}

func present[T any](node *T) (any, bool) {
	return node, node != nil
}
