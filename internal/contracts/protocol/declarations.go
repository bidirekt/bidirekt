package protocol

import (
	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

type Declarations struct {
	Resources       []ResourceDeclaration
	Schemas         []SchemaDeclaration
	Catalog         map[string]contract.SchemasMap
	ExtensionPieces map[string][]ExtensionPiece
	Extensions      map[string]any
	Formats         []string
}

// BlockDeclarations are what one block declares; its Schemas are generated, each in a namespace the protocol chooses.
type BlockDeclarations struct {
	Resources []ResourceDeclaration
	Schemas   []SchemaDeclaration
	Extension any
}

type ExtensionPiece struct {
	Source string
	Value  any
}

type ResourceDeclaration struct {
	Source   string
	Path     contract.ResourcePath
	Resource model.UploadedResource
}

// NewResourceDeclaration gives resource its one body from source: the schema schemaName in namespace, or none when
// schemaName is null.
func NewResourceDeclaration(
	source string,
	path contract.ResourcePath,
	resource model.Resource,
	namespace string,
	schemaName null.String,
) ResourceDeclaration {
	body := model.ResourceBody{Source: source}
	if schemaName.Valid {
		body.Namespace = namespace
		body.SchemaName = schemaName
	}

	resource.Bodies = []model.ResourceBody{body}

	return ResourceDeclaration{Source: source, Path: path, Resource: model.UploadedResource{Resource: resource}}
}

func (this ResourceDeclaration) WithoutSchema() bool {
	return !this.Resource.Bodies[0].SchemaName.Valid
}

func (this ResourceDeclaration) Namespace() string {
	return this.Resource.Bodies[0].Namespace
}

func (this ResourceDeclaration) SchemaName() string {
	return this.Resource.Bodies[0].SchemaName.String
}

type SchemaDeclaration struct {
	Source        string
	Namespace     string
	Name          string
	Schema        contract.Schema
	KeepUnreached bool
}

// AddSchema keeps the first schema of a name as the one the catalog resolves; a later one is left to the duplicate rule.
func (this *Declarations) AddSchema(schema SchemaDeclaration) {
	this.Schemas = append(this.Schemas, schema)

	if this.Catalog == nil {
		this.Catalog = map[string]contract.SchemasMap{}
	}

	if this.Catalog[schema.Namespace] == nil {
		this.Catalog[schema.Namespace] = contract.SchemasMap{}
	}

	if _, declared := this.Catalog[schema.Namespace][schema.Name]; !declared {
		this.Catalog[schema.Namespace][schema.Name] = schema.Schema
	}
}

func (this *Declarations) AddExtensionPiece(protocolName string, piece ExtensionPiece) {
	if this.ExtensionPieces == nil {
		this.ExtensionPieces = map[string][]ExtensionPiece{}
	}

	this.ExtensionPieces[protocolName] = append(this.ExtensionPieces[protocolName], piece)
}
