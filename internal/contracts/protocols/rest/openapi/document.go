package openapi

import (
	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"

	"github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
)

// The document holds only the keys the conversion reads; every other key is left undecoded.
type document struct {
	OpenAPI    any                  `yaml:"openapi"`
	Swagger    any                  `yaml:"swagger"`
	Paths      map[string]*pathItem `yaml:"paths"`
	Components components           `yaml:"components"`
}

type components struct {
	Schemas       map[string]*schema      `yaml:"schemas"`
	Responses     map[string]*response    `yaml:"responses"`
	RequestBodies map[string]*requestBody `yaml:"requestBodies"`
	PathItems     map[string]*pathItem    `yaml:"pathItems"`
}

// pathItem holds the $ref and the operation of each method rest.Methods names; every other key is left undecoded.
type pathItem struct {
	Ref        string
	operations map[string]*operation
}

func (this *pathItem) UnmarshalYAML(unmarshal func(any) error) error {
	var entries map[string]*undecoded
	if err := decodeMapping(unmarshal, &entries); err != nil {
		return err
	}

	if ref := entries["$ref"]; ref != nil {
		if err := ref.decodeInto(&this.Ref); err != nil {
			return err
		}
	}

	this.operations = map[string]*operation{}

	for _, method := range rest.Methods() {
		entry := entries[method.Name]
		if entry == nil {
			continue
		}

		operation := &operation{}
		if err := entry.decodeInto(operation); err != nil {
			return err
		}

		this.operations[method.Name] = operation
	}

	return nil
}

// undecoded keeps a value as written, for its reader to decode once it knows into what.
type undecoded struct {
	node ast.Node
}

func (this *undecoded) UnmarshalYAML(node ast.Node) error {
	this.node = node

	return nil
}

func (this *undecoded) decodeInto(target any) error {
	return yaml.NodeToValue(this.node, target)
}

func (this *pathItem) operation(method string) *operation {
	return this.operations[method]
}

type operation struct {
	RequestBody *requestBody         `yaml:"requestBody"`
	Responses   map[string]*response `yaml:"responses"`
}

type requestBody struct {
	Ref     string                `yaml:"$ref"`
	Content map[string]*mediaType `yaml:"content"`
}

type response struct {
	Ref     string                `yaml:"$ref"`
	Content map[string]*mediaType `yaml:"content"`
}

type plainResponse response

func (this *response) UnmarshalYAML(unmarshal func(any) error) error {
	return decodeMapping(unmarshal, (*plainResponse)(this))
}

type mediaType struct {
	Schema *schema `yaml:"schema"`
}

type schema struct {
	Ref                  string             `yaml:"$ref"`
	Type                 typeList           `yaml:"type"`
	Format               string             `yaml:"format"`
	Title                string             `yaml:"title"`
	Properties           map[string]*schema `yaml:"properties"`
	Required             []string           `yaml:"required"`
	AdditionalProperties *schema            `yaml:"additionalProperties"`
	Items                *schema            `yaml:"items"`
	Enum                 []any              `yaml:"enum"`
	Const                any                `yaml:"const"`
	Nullable             bool               `yaml:"nullable"`
	ReadOnly             bool               `yaml:"readOnly"`
	WriteOnly            bool               `yaml:"writeOnly"`
	AllOf                []*schema          `yaml:"allOf"`
	OneOf                []*schema          `yaml:"oneOf"`
	AnyOf                []*schema          `yaml:"anyOf"`
	Discriminator        *discriminator     `yaml:"discriminator"`
	Defs                 map[string]*schema `yaml:"$defs"`
	// boolean is set for a schema written as true or false (OpenAPI 3.1).
	boolean *bool
}

type plainSchema schema

func (this *schema) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	if boolean, isBoolean := raw.(bool); isBoolean {
		this.boolean = &boolean

		return nil
	}

	return unmarshal((*plainSchema)(this))
}

type discriminator struct {
	PropertyName string            `yaml:"propertyName"`
	Mapping      map[string]string `yaml:"mapping"`
}

// typeList is `type` written as one name (OpenAPI 3.0) or as a list of names (3.1).
type typeList []string

func (this *typeList) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	switch written := raw.(type) {
	case string:
		*this = typeList{written}
	case []any:
		for _, name := range written {
			if text, isText := name.(string); isText {
				*this = append(*this, text)
			}
		}
	}

	return nil
}

// decodeMapping leaves a value that is not a mapping undecoded: under paths and responses only an extension (x-) holds one.
func decodeMapping(unmarshal func(any) error, fields any) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}

	if _, isMapping := raw.(map[string]any); !isMapping {
		return nil
	}

	return unmarshal(fields)
}
