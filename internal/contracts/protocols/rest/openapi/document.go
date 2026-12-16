package openapi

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

type pathItem struct {
	Ref    string     `yaml:"$ref"`
	Get    *operation `yaml:"get"`
	Put    *operation `yaml:"put"`
	Post   *operation `yaml:"post"`
	Patch  *operation `yaml:"patch"`
	Delete *operation `yaml:"delete"`
	Query  *operation `yaml:"query"`
}

type plainPathItem pathItem

func (this *pathItem) UnmarshalYAML(unmarshal func(any) error) error {
	return decodeMapping(unmarshal, (*plainPathItem)(this))
}

func (this *pathItem) operation(method string) *operation {
	switch method {
	case "get":
		return this.Get
	case "put":
		return this.Put
	case "post":
		return this.Post
	case "patch":
		return this.Patch
	case "delete":
		return this.Delete
	case "query":
		return this.Query
	default:
		return nil
	}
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
