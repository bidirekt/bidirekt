package validator_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/mapper/fragmentmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/contracts/validator"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

const validEndpointsYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
      post:
        request: Pet
        responses:
          201: Pet
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: Invoice
`

const validSchemasYAML = `contract: bidirekt
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
  Invoice:
    type: object
    properties:
      total:
        type: integer
`

const unresolvedNamesYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Missing
      post:
        request: AlsoMissing
consumes:
  payments:
    rest:
      /invoices:
        put:
          request: Gone
          responses:
            200: Vanished
`

const unreachedRefYAML = `contract: bidirekt
schemas:
  Invoice:
    type: object
    properties:
      payment:
        ref: Payment
      lines:
        type: array
        items:
          ref: Line
`

const refBehindRefYAML = `contract: bidirekt
schemas:
  Pets:
    type: array
    items:
      ref: Pet
  Pet:
    type: object
    properties:
      owner:
        ref: Ghost
`

const unresolvedMapValuesRefYAML = `contract: bidirekt
schemas:
  Prices:
    type: map
    values:
      ref: Price
`

const unresolvedNestedMapValuesRefsYAML = `contract: bidirekt
schemas:
  Catalog:
    type: object
    properties:
      prices:
        type: map
        values:
          ref: Price
  PriceHistory:
    type: map
    values:
      type: array
      items:
        ref: Price
  PriceTables:
    type: array
    items:
      type: map
      values:
        ref: Price
`

const unresolvedWholeSchemaRefYAML = `contract: bidirekt
schemas:
  Order:
    ref: Missing
`

const unresolvedArrayItemsRefYAML = `contract: bidirekt
schemas:
  Tags:
    type: array
    items:
      ref: Missing
`

const cyclicSchemasYAML = `contract: bidirekt
schemas:
  Pet:
    type: object
    properties:
      owner:
        ref: Owner
  Owner:
    type: object
    properties:
      pet:
        ref: Pet
`

const selfReferencingCommentYAML = `contract: bidirekt
schemas:
  Comment:
    type: object
    properties:
      replies:
        type: array
        items:
          ref: Comment
`

const nodeChildrenMapCycleYAML = `contract: bidirekt
schemas:
  Node:
    type: object
    properties:
      children:
        type: map
        values:
          ref: Node
`

const postUserCycleYAML = `contract: bidirekt
schemas:
  Post:
    type: object
    properties:
      author:
        ref: User
  User:
    type: object
    properties:
      posts:
        type: array
        items:
          ref: Post
`

const feedReachingCommentCycleYAML = `contract: bidirekt
schemas:
  Feed:
    type: object
    properties:
      comment:
        ref: Comment
  Comment:
    type: object
    properties:
      reply:
        ref: Reply
  Reply:
    type: object
    properties:
      parent:
        ref: Comment
`

const loopYAML = `contract: bidirekt
schemas:
  Loop:
    ref: Loop
`

const refCycleYAML = `contract: bidirekt
schemas:
  B:
    ref: A
  A:
    ref: B
  Pet:
    type: object
    properties:
      owner:
        ref: A
`

const refCycleReachedByAChainYAML = `contract: bidirekt
schemas:
  Entry:
    ref: Middle
  Middle:
    ref: Ring
  Ring:
    ref: Ringside
  Ringside:
    ref: Ring
`

const nullableRefCycleYAML = `contract: bidirekt
schemas:
  MaybePet:
    ref: Pet
    nullable: true
  Pet:
    ref: MaybePet
`

const longRefChainYAML = `contract: bidirekt
schemas:
  Feed:
    type: object
    properties:
      posts:
        type: array
        items:
          ref: Post
  Post:
    type: object
    properties:
      author:
        ref: Author
  Author:
    type: object
    properties:
      details:
        ref: Details
  Details:
    type: object
    properties:
      avatars:
        type: array
        items:
          ref: Avatar
  Avatar:
    type: object
    properties:
      url:
        type: string
`

const siblingBranchesYAML = `contract: bidirekt
schemas:
  Post:
    type: object
    properties:
      author:
        ref: User
      editor:
        ref: User
  User:
    type: object
    properties:
      name:
        type: string
`

const petsResponseYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
`

const petsRequestYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      post:
        request: Pet
        responses:
          201: Pet
`

const invoicesConsumerYAML = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: Invoice
`

const invoiceStringConsumerYAML = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceString
schemas:
  InvoiceString:
    type: object
    properties:
      id:
        type: string
`

const invoiceIntegerConsumerYAML = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceInteger
schemas:
  InvoiceInteger:
    type: object
    properties:
      id:
        type: integer
`

type validatedFile struct {
	source string
	raw    string
}

func validateFiles(t *testing.T, files ...validatedFile) []violation.Violation {
	t.Helper()

	fragments := make([]contract.Fragment, 0, len(files))
	for _, file := range files {
		var document any
		require.NoError(t, yaml.Unmarshal([]byte(file.raw), &document))

		fragments = append(fragments, contract.Fragment{Source: file.source, Document: document})
	}

	return validator.Validate(fragmentmapper.ToDeclarations(fragments, protocol.NewRegistry([]protocol.Protocol{restcontracts.New()})))
}

func deepInlinePetYAML(levels int) string {
	var source strings.Builder

	source.WriteString("contract: bidirekt\nschemas:\n  Pet:\n")
	indent := "    "

	for level := 1; level <= levels; level++ {
		source.WriteString(indent + "type: object\n")
		source.WriteString(indent + "properties:\n")
		indent += "  "
		fmt.Fprintf(&source, "%sl%d:\n", indent, level)
		indent += "  "
	}

	source.WriteString(indent + "type: string\n")

	return source.String()
}

func TestValidate_ValidContractAcrossFragments_ReportsNothing(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"endpoints.yaml", validEndpointsYAML},
		validatedFile{"schemas.yaml", validSchemasYAML},
	)

	assert.Empty(t, violations)
}

func TestValidate_UnresolvedSchemaNames_NameTheResourceThatCitesThem(t *testing.T) {
	violations := validateFiles(t, validatedFile{"api.yaml", unresolvedNamesYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "consumes;payments;rest;/invoices;put;request",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "Gone", "resource": "consumes payments PUT /invoices request"},
		},
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "consumes;payments;rest;/invoices;put;responses;200",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "Vanished", "resource": "consumes payments PUT /invoices 200"},
		},
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "provides;rest;/pets;get;responses;200",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "Missing", "resource": "provides GET /pets 200"},
		},
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "provides;rest;/pets;post;request",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "AlsoMissing", "resource": "provides POST /pets request"},
		},
	}, violations)
}

func TestValidate_UnresolvedRefInNeverReferencedSchema_ReportsEachRefSite(t *testing.T) {
	violations := validateFiles(t, validatedFile{"billing.yaml", unreachedRefYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Invoice;properties;lines;items",
			Source:    "billing.yaml",
			Details:   map[string]any{"schema": "Line", "property": "Invoice.lines[]"},
		},
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Invoice;properties;payment",
			Source:    "billing.yaml",
			Details:   map[string]any{"schema": "Payment", "property": "Invoice.payment"},
		},
	}, violations)
}

func TestValidate_UnresolvedRefBehindAResolvedRef_ReportedOnceWhereWritten(t *testing.T) {
	violations := validateFiles(t, validatedFile{"schemas.yaml", refBehindRefYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Pet;properties;owner",
			Source:    "schemas.yaml",
			Details:   map[string]any{"schema": "Ghost", "property": "Pet.owner"},
		},
	}, violations)
}

func TestValidate_UnresolvedRefUnderMapValues_ReportedAtTheValues(t *testing.T) {
	violations := validateFiles(t, validatedFile{"prices.yaml", unresolvedMapValuesRefYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Prices;values",
			Source:    "prices.yaml",
			Details:   map[string]any{"schema": "Price", "property": "Prices{}"},
		},
	}, violations)
}

func TestValidate_UnresolvedRefsUnderNestedMapValues_ReportEachRefSite(t *testing.T) {
	violations := validateFiles(t, validatedFile{"prices.yaml", unresolvedNestedMapValuesRefsYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Catalog;properties;prices;values",
			Source:    "prices.yaml",
			Details:   map[string]any{"schema": "Price", "property": "Catalog.prices{}"},
		},
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;PriceHistory;values;items",
			Source:    "prices.yaml",
			Details:   map[string]any{"schema": "Price", "property": "PriceHistory{}[]"},
		},
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;PriceTables;items;values",
			Source:    "prices.yaml",
			Details:   map[string]any{"schema": "Price", "property": "PriceTables[]{}"},
		},
	}, violations)
}

func TestValidate_UnresolvedRefAsTheWholeSchema_ReportedAtTheSchema(t *testing.T) {
	violations := validateFiles(t, validatedFile{"orders.yaml", unresolvedWholeSchemaRefYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Order",
			Source:    "orders.yaml",
			Details:   map[string]any{"schema": "Missing", "property": "Order"},
		},
	}, violations)
}

func TestValidate_UnresolvedRefUnderArrayItems_ReportedAtTheItems(t *testing.T) {
	violations := validateFiles(t, validatedFile{"tags.yaml", unresolvedArrayItemsRefYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Tags;items",
			Source:    "tags.yaml",
			Details:   map[string]any{"schema": "Missing", "property": "Tags[]"},
		},
	}, violations)
}

func TestValidate_RecursiveSchemas_ReportNothing(t *testing.T) {
	cases := map[string]string{
		"two schemas pointing at each other": cyclicSchemasYAML,
		"a comment replying to comments":     selfReferencingCommentYAML,
		"a node whose map values are nodes":  nodeChildrenMapCycleYAML,
		"a post and its author":              postUserCycleYAML,
		"a schema reaching a recursive pair": feedReachingCommentCycleYAML,
	}

	for name, schemas := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, validateFiles(t, validatedFile{"schemas.yaml", schemas}))
		})
	}
}

func TestValidate_ASchemaThatOnlyRefersToItself_IsARefCycle(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.ref_cycle",
			Path:      "schemas;Loop",
			Source:    "schemas.yaml",
			Details:   map[string]any{"schemas": []string{"Loop"}},
		},
	}, validateFiles(t, validatedFile{"schemas.yaml", loopYAML}))
}

func TestValidate_SchemasThatOnlyReferToEachOther_AreOneRefCycleAtItsFirstName(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.ref_cycle",
			Path:      "schemas;A",
			Source:    "schemas.yaml",
			Details:   map[string]any{"schemas": []string{"A", "B"}},
		},
	}, validateFiles(t, validatedFile{"schemas.yaml", refCycleYAML}))
}

func TestValidate_ARefChainEndingInACycle_ReportsOnlyTheCycle(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.ref_cycle",
			Path:      "schemas;Ring",
			Source:    "schemas.yaml",
			Details:   map[string]any{"schemas": []string{"Ring", "Ringside"}},
		},
	}, validateFiles(t, validatedFile{"schemas.yaml", refCycleReachedByAChainYAML}))
}

func TestValidate_ANullableRefInTheCycle_IsStillARefCycle(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.ref_cycle",
			Path:      "schemas;MaybePet",
			Source:    "schemas.yaml",
			Details:   map[string]any{"schemas": []string{"MaybePet", "Pet"}},
		},
	}, validateFiles(t, validatedFile{"schemas.yaml", nullableRefCycleYAML}))
}

func TestValidate_RefCyclesAcrossFiles_ReportAtTheFirstNameWhereItIsWritten(t *testing.T) {
	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.ref_cycle",
			Path:      "schemas;A",
			Source:    "a.yaml",
			Details:   map[string]any{"schemas": []string{"A", "B"}},
		},
	}, validateFiles(t,
		validatedFile{"b.yaml", "contract: bidirekt\nschemas:\n  B:\n    ref: A\n"},
		validatedFile{"a.yaml", "contract: bidirekt\nschemas:\n  A:\n    ref: B\n"},
	))
}

func TestValidate_LongRefChainWithoutLoop_ReportsNothing(t *testing.T) {
	violations := validateFiles(t, validatedFile{"schemas.yaml", longRefChainYAML})

	assert.Empty(t, violations)
}

func TestValidate_SameSchemaOnSiblingBranches_ReportsNothing(t *testing.T) {
	violations := validateFiles(t, validatedFile{"schemas.yaml", siblingBranchesYAML})

	assert.Empty(t, violations)
}

func TestValidate_DeepInlineNesting_ReportsNothing(t *testing.T) {
	violations := validateFiles(t, validatedFile{"schemas.yaml", deepInlinePetYAML(50)})

	assert.Empty(t, violations)
}

func TestValidate_DuplicateSchema_NamesBothSources(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"schemas.yaml", validSchemasYAML},
		validatedFile{"billing.yaml", validSchemasYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.duplicate",
			Path:      "schemas;Invoice",
			Source:    "schemas.yaml",
			Details:   map[string]any{"schema": "Invoice", "declaredIn": "billing.yaml"},
		},
		{
			ErrorCode: "schema.duplicate",
			Path:      "schemas;Pet",
			Source:    "schemas.yaml",
			Details:   map[string]any{"schema": "Pet", "declaredIn": "billing.yaml"},
		},
	}, violations)
}

func TestValidate_DuplicateProvidedResources_NameTheResourceAndBothSources(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"a.yaml", petsResponseYAML},
		validatedFile{"b.yaml", petsResponseYAML},
		validatedFile{"c.yaml", petsRequestYAML},
		validatedFile{"d.yaml", petsRequestYAML},
		validatedFile{"schemas.yaml", validSchemasYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.duplicate",
			Path:      "provides;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details:   map[string]any{"resource": "provides GET /pets 200", "declaredIn": "a.yaml", "declaredAt": "provides;rest;/pets;get;responses;200"},
		},
		{
			ErrorCode: "resource.duplicate",
			Path:      "provides;rest;/pets;post;request",
			Source:    "d.yaml",
			Details:   map[string]any{"resource": "provides POST /pets request", "declaredIn": "c.yaml", "declaredAt": "provides;rest;/pets;post;request"},
		},
		{
			ErrorCode: "resource.duplicate",
			Path:      "provides;rest;/pets;post;responses;201",
			Source:    "d.yaml",
			Details:   map[string]any{"resource": "provides POST /pets 201", "declaredIn": "c.yaml", "declaredAt": "provides;rest;/pets;post;responses;201"},
		},
	}, violations)
}

func TestValidate_DuplicateConsumedResource_ReportsNothing(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"e.yaml", invoicesConsumerYAML},
		validatedFile{"f.yaml", invoicesConsumerYAML},
		validatedFile{"schemas.yaml", validSchemasYAML},
	)

	assert.Empty(t, violations)
}

func TestValidate_BothProvidedSpellingsInOneFile_ReportsDuplicateResource(t *testing.T) {
	bothSpellings := `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
    /pets/:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
`

	violations := validateFiles(t, validatedFile{"pets.yaml", bothSpellings})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.duplicate",
			Path:      "provides;rest;/pets/;get;responses;200",
			Source:    "pets.yaml",
			Details:   map[string]any{"resource": "provides GET /pets 200", "declaredIn": "pets.yaml", "declaredAt": "provides;rest;/pets;get;responses;200"},
		},
	}, violations)
}

func TestValidate_BothConsumedSpellingsInOneFile_ReportsNothing(t *testing.T) {
	bothSpellings := `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: Invoice
      /invoices/:
        get:
          responses:
            200: Invoice
schemas:
  Invoice:
    type: object
    properties:
      total:
        type: integer
`

	violations := validateFiles(t, validatedFile{"invoices.yaml", bothSpellings})

	assert.Empty(t, violations)
}

func TestValidate_ConsumedResourceWithConflictingTypes_NamesBothDeclarations(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", invoiceIntegerConsumerYAML},
		validatedFile{"a.yaml", invoiceStringConsumerYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes payments GET /invoices 200",
				"property":     "$.id",
				"type":         "integer",
				"declaredIn":   "a.yaml",
				"declaredType": "string",
			},
		},
	}, violations)
}

func TestValidate_ConsumedPropertyAsAMapAndAsAnObject_IsATypeConflict(t *testing.T) {
	const asAMap = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceWithMapLines
schemas:
  InvoiceWithMapLines:
    type: object
    properties:
      lines:
        type: map
        values:
          type: integer
`
	const asAnObject = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceWithObjectLines
schemas:
  InvoiceWithObjectLines:
    type: object
    properties:
      lines:
        type: object
        properties:
          first:
            type: integer
`

	violations := validateFiles(t,
		validatedFile{"b.yaml", asAMap},
		validatedFile{"a.yaml", asAnObject},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes payments GET /invoices 200",
				"property":     "$.lines",
				"type":         "map",
				"declaredIn":   "a.yaml",
				"declaredType": "object",
			},
		},
	}, violations)
}

func TestValidate_ConsumedResourceWithConflictingTypesInOneFile_NamesTheFileTwice(t *testing.T) {
	bothSpellings := `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceString
      /invoices/:
        get:
          responses:
            200: InvoiceInteger
schemas:
  InvoiceString:
    type: object
    properties:
      id:
        type: string
  InvoiceInteger:
    type: object
    properties:
      id:
        type: integer
`

	violations := validateFiles(t, validatedFile{"invoices.yaml", bothSpellings})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "invoices.yaml",
			Details: map[string]any{
				"resource":     "consumes payments GET /invoices 200",
				"property":     "$.id",
				"type":         "integer",
				"declaredIn":   "invoices.yaml",
				"declaredType": "string",
			},
		},
	}, violations)
}

func TestValidate_SeveralConflictingProperties_ReportEachInPropertyPathOrder(t *testing.T) {
	invoice := `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: Invoice
schemas:
  Invoice:
    type: object
    properties:
      total:
        type: integer
      id:
        type: string
`

	charge := `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: Charge
schemas:
  Charge:
    type: object
    properties:
      total:
        type: float
      id:
        type: integer
`

	violations := validateFiles(t,
		validatedFile{"a.yaml", invoice},
		validatedFile{"b.yaml", charge},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes payments GET /invoices 200",
				"property":     "$.id",
				"type":         "integer",
				"declaredIn":   "a.yaml",
				"declaredType": "string",
			},
		},
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes payments GET /invoices 200",
				"property":     "$.total",
				"type":         "float",
				"declaredIn":   "a.yaml",
				"declaredType": "integer",
			},
		},
	}, violations)
}

func TestValidate_ConflictAgainstUnresolvedSchema_ReportsOnlyTheUnresolvedName(t *testing.T) {
	ghost := `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: Ghost
`

	violations := validateFiles(t,
		validatedFile{"a.yaml", invoiceStringConsumerYAML},
		validatedFile{"b.yaml", ghost},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "b.yaml",
			Details:   map[string]any{"schema": "Ghost", "resource": "consumes payments GET /invoices 200"},
		},
	}, violations)
}

func TestValidate_TrailingSlashInAnotherFile_CollidesAsDuplicateResource(t *testing.T) {
	slashed := `contract: bidirekt
provides:
  rest:
    /pets/:
      get:
        responses:
          200: Pet
`

	violations := validateFiles(t,
		validatedFile{"a.yaml", petsResponseYAML},
		validatedFile{"b.yaml", slashed},
		validatedFile{"schemas.yaml", validSchemasYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.duplicate",
			Path:      "provides;rest;/pets/;get;responses;200",
			Source:    "b.yaml",
			Details:   map[string]any{"resource": "provides GET /pets 200", "declaredIn": "a.yaml", "declaredAt": "provides;rest;/pets;get;responses;200"},
		},
	}, violations)
}

func TestValidate_TwoProvidedPathsWithOneIdentity_ReportsDuplicateResourceAtBothPaths(t *testing.T) {
	declaredAs := func(source, path string) protocol.ResourceDeclaration {
		return protocol.ResourceDeclaration{
			Source:        source,
			Path:          contract.NewResourcePath(path),
			WithoutSchema: true,
			Resource: model.UploadedResource{Resource: model.Resource{
				Direction: model.Provides,
				Protocol:  restmodel.Protocol,
				Body:      model.Output,
				Identity:  restmodel.Identity{Endpoint: "/pets/*", Method: "get", Status: "200"},
			}},
		}
	}

	violations := validator.Validate(protocol.Declarations{Resources: []protocol.ResourceDeclaration{
		declaredAs("openapi.yaml", "paths;/pets/{id};get;responses;200"),
		declaredAs("openapi.yaml", "paths;/pets/{name};get;responses;200"),
	}})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.duplicate",
			Path:      "paths;/pets/{name};get;responses;200",
			Source:    "openapi.yaml",
			Details: map[string]any{
				"resource":   "provides GET /pets/* 200",
				"declaredIn": "openapi.yaml",
				"declaredAt": "paths;/pets/{id};get;responses;200",
			},
		},
	}, violations)
}

func TestValidate_SameInputTwice_ReportsTheSameOrder(t *testing.T) {
	files := []validatedFile{
		{"api.yaml", unresolvedNamesYAML},
		{"billing.yaml", unreachedRefYAML},
		{"schemas.yaml", cyclicSchemasYAML},
	}

	first := validateFiles(t, files...)
	second := validateFiles(t, files...)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "consumes;payments;rest;/invoices;put;request",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "Gone", "resource": "consumes payments PUT /invoices request"},
		},
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "consumes;payments;rest;/invoices;put;responses;200",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "Vanished", "resource": "consumes payments PUT /invoices 200"},
		},
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "provides;rest;/pets;get;responses;200",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "Missing", "resource": "provides GET /pets 200"},
		},
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "provides;rest;/pets;post;request",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "AlsoMissing", "resource": "provides POST /pets request"},
		},
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Invoice;properties;lines;items",
			Source:    "billing.yaml",
			Details:   map[string]any{"schema": "Line", "property": "Invoice.lines[]"},
		},
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Invoice;properties;payment",
			Source:    "billing.yaml",
			Details:   map[string]any{"schema": "Payment", "property": "Invoice.payment"},
		},
	}, first)
	assert.Equal(t, first, second)
}

const invoiceNumberConsumerYAML = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceNumber
schemas:
  InvoiceNumber:
    type: object
    properties:
      id:
        type: number
`

func TestValidate_NumberProperty_ReportsNothing(t *testing.T) {
	violations := validateFiles(t, validatedFile{"invoices.yaml", invoiceNumberConsumerYAML})

	assert.Empty(t, violations)
}

func TestValidate_ConsumedResourceWithNumberAndIntegerTypes_IsATypeConflict(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", invoiceNumberConsumerYAML},
		validatedFile{"a.yaml", invoiceIntegerConsumerYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes payments GET /invoices 200",
				"property":     "$.id",
				"type":         "number",
				"declaredIn":   "a.yaml",
				"declaredType": "integer",
			},
		},
	}, violations)
}

const undescribedBodiesYAML = `contract: bidirekt
provides:
  rest:
    /files/*:
      get:
        responses:
          200: ~
      delete:
        responses:
          204:
    /files:
      post:
        request: ~
consumes:
  storage:
    rest:
      /files:
        post:
          request: ~
          responses:
            201:
`

const emptySchemaNamesYAML = `contract: bidirekt
provides:
  rest:
    /files:
      post:
        request: ""
        responses:
          204: ""
`

const undescribedUploadYAML = `contract: bidirekt
provides:
  rest:
    /files:
      post:
        request: ~
`

func TestValidate_UndescribedBodies_ReportNothing(t *testing.T) {
	violations := validateFiles(t, validatedFile{"files.yaml", undescribedBodiesYAML})

	assert.Empty(t, violations)
}

func TestValidate_EmptySchemaNames_ReportUnresolvedName(t *testing.T) {
	violations := validateFiles(t, validatedFile{"files.yaml", emptySchemaNamesYAML})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "provides;rest;/files;post;request",
			Source:    "files.yaml",
			Details:   map[string]any{"schema": "", "resource": "provides POST /files request"},
		},
		{
			ErrorCode: "schema.unresolved_name",
			Path:      "provides;rest;/files;post;responses;204",
			Source:    "files.yaml",
			Details:   map[string]any{"schema": "", "resource": "provides POST /files 204"},
		},
	}, violations)
}

func TestValidate_UndescribedProvidedRequestDeclaredTwice_ReportsDuplicateResource(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"a.yaml", undescribedUploadYAML},
		validatedFile{"b.yaml", undescribedUploadYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.duplicate",
			Path:      "provides;rest;/files;post;request",
			Source:    "b.yaml",
			Details:   map[string]any{"resource": "provides POST /files request", "declaredIn": "a.yaml", "declaredAt": "provides;rest;/files;post;request"},
		},
	}, violations)
}

const orderWithStringCitiesYAML = `contract: bidirekt
consumes:
  shop:
    rest:
      /orders:
        get:
          responses:
            200: OrderRead
schemas:
  OrderRead:
    type: object
    properties:
      billing: { ref: AddressRead }
      shipping: { ref: AddressRead }
      history:
        type: array
        items: { ref: AddressRead }
  AddressRead:
    type: object
    properties:
      city: { type: string }
`

const orderWithIntegerCitiesYAML = `contract: bidirekt
consumes:
  shop:
    rest:
      /orders:
        get:
          responses:
            200: OrderSummary
schemas:
  OrderSummary:
    type: object
    properties:
      billing: { ref: AddressSummary }
      shipping: { ref: AddressSummary }
  AddressSummary:
    type: object
    properties:
      city: { type: integer }
`

func TestValidate_ConflictInsideASchemaUsedInManyPlaces_ReportedOnceAtItsFirstPath(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"a.yaml", orderWithStringCitiesYAML},
		validatedFile{"b.yaml", orderWithIntegerCitiesYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;shop;rest;/orders;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes shop GET /orders 200",
				"property":     "$.billing.city",
				"type":         "integer",
				"declaredIn":   "a.yaml",
				"declaredType": "string",
			},
		},
	}, violations)
}

func TestValidate_ConflictingCollections_ReportedOnTheCollectionOnly(t *testing.T) {
	listOfLines := `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceLines
schemas:
  InvoiceLines:
    type: object
    properties:
      lines:
        type: array
        items:
          type: object
          properties:
            total: { type: integer }
`
	mapOfLines := `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: InvoiceLineMap
schemas:
  InvoiceLineMap:
    type: object
    properties:
      lines:
        type: object
        properties:
          total: { type: string }
`

	violations := validateFiles(t,
		validatedFile{"a.yaml", listOfLines},
		validatedFile{"b.yaml", mapOfLines},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;payments;rest;/invoices;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes payments GET /invoices 200",
				"property":     "$.lines",
				"type":         "object",
				"declaredIn":   "a.yaml",
				"declaredType": "array",
			},
		},
	}, violations)
}

func TestValidate_ConflictInsideRecursiveSchemas_EndsAndIsReportedOnce(t *testing.T) {
	stringText := `contract: bidirekt
consumes:
  blog:
    rest:
      /comments:
        get:
          responses:
            200: Comment
schemas:
  Comment:
    type: object
    properties:
      text: { type: string }
      replies:
        type: array
        items: { ref: Comment }
`
	integerText := `contract: bidirekt
consumes:
  blog:
    rest:
      /comments:
        get:
          responses:
            200: Reply
schemas:
  Reply:
    type: object
    properties:
      text: { type: integer }
      replies:
        type: array
        items: { ref: Reply }
`

	var conflicts []violation.Violation
	for _, found := range validateFiles(t, validatedFile{"a.yaml", stringText}, validatedFile{"b.yaml", integerText}) {
		if found.ErrorCode == "resource.type_conflict" {
			conflicts = append(conflicts, found)
		}
	}

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;blog;rest;/comments;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes blog GET /comments 200",
				"property":     "$.text",
				"type":         "integer",
				"declaredIn":   "a.yaml",
				"declaredType": "string",
			},
		},
	}, conflicts)
}

func petStatusConsumerYAML(schema, status string) string {
	return `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ` + schema + `
schemas:
  ` + schema + `:
    type: object
    properties:
      status:
` + status
}

func TestValidate_ConsumedEnumWithDifferentValues_IsATypeConflictNamingBothValueLists(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petStatusConsumerYAML("PetB", "        type: enum\n        members: [b, a]\n")},
		validatedFile{"a.yaml", petStatusConsumerYAML("PetA", "        type: enum\n        members: [c, a]\n")},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;petstore_api;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":       "consumes petstore_api GET /pets 200",
				"property":       "$.status",
				"type":           "enum",
				"declaredIn":     "a.yaml",
				"declaredType":   "enum",
				"values":         "a, b",
				"declaredValues": "a, c",
			},
		},
	}, violations)
}

func TestValidate_ConsumedEnumWithTheSameValuesInAnotherOrder_ReportsNothing(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petStatusConsumerYAML("PetB", "        type: enum\n        members: [b, a]\n")},
		validatedFile{"a.yaml", petStatusConsumerYAML("PetA", "        type: enum\n        members: [a, b]\n")},
	)

	assert.Empty(t, violations)
}

func TestValidate_ConsumedEnumAndString_IsATypeConflictWithoutValues(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petStatusConsumerYAML("PetB", "        type: string\n")},
		validatedFile{"a.yaml", petStatusConsumerYAML("PetA", "        type: enum\n        members: [a, b]\n")},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;petstore_api;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes petstore_api GET /pets 200",
				"property":     "$.status",
				"type":         "string",
				"declaredIn":   "a.yaml",
				"declaredType": "enum",
			},
		},
	}, violations)
}

const orderPaymentUnionYAML = `contract: bidirekt
provides:
  rest:
    /orders:
      get:
        responses:
          200: Order
schemas:
  Order:
    type: object
    properties:
      payment:
        type: union
        members:
          card: { ref: CardPayment }
          pix:  { ref: PixPayment }
  CardPayment:
    type: object
    properties:
      number: { type: string }
  PixPayment:
    type: object
    properties:
      key: { type: string }
`

func TestValidate_UnionOfDeclaredSchemas_ReportsNothing(t *testing.T) {
	violations := validateFiles(t, validatedFile{"api.yaml", orderPaymentUnionYAML})

	assert.Empty(t, violations)
}

func TestValidate_UnionMemberRefToAnUndeclaredSchema_ReportedAtTheMember(t *testing.T) {
	violations := validateFiles(t, validatedFile{"api.yaml", strings.Replace(orderPaymentUnionYAML, "ref: PixPayment", "ref: BoletoPayment", 1)})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Order;properties;payment;members;pix",
			Source:    "api.yaml",
			Details:   map[string]any{"schema": "BoletoPayment", "property": "Order.payment(pix)"},
		},
	}, violations)
}

func orderPaymentConsumerYAML(schema, members string) string {
	return `contract: bidirekt
consumes:
  shop_api:
    rest:
      /orders:
        get:
          responses:
            200: ` + schema + `
schemas:
  ` + schema + `:
    type: object
    properties:
      payment:
        type: union
        members:
` + members
}

const paymentSchemasYAML = `contract: bidirekt
schemas:
  CardPayment:
    type: object
    properties:
      number: { type: string }
  PixPayment:
    type: object
    properties:
      key: { type: string }
`

func TestValidate_ConsumedUnionWithDifferentMembers_JoinsThemWithoutAConflict(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"a.yaml", orderPaymentConsumerYAML("OrderA", "          card: { ref: CardPayment }\n")},
		validatedFile{"b.yaml", orderPaymentConsumerYAML("OrderB", "          card: { ref: CardPayment }\n          pix: { ref: PixPayment }\n")},
		validatedFile{"payments.yaml", paymentSchemasYAML},
	)

	assert.Empty(t, violations)
}

func petConsumerYAML(schema, bornAt string) string {
	return `contract: bidirekt
consumes:
  petstore:
    rest:
      /pets:
        get:
          responses:
            200: ` + schema + `
schemas:
  ` + schema + `:
    type: object
    properties:
      bornAt:
` + bornAt
}

func TestValidate_ConsumedPropertyWithDifferentScalars_IsATypeConflictNamingTheScalars(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petConsumerYAML("PetWithDate", "        type: scalar\n        name: Date\n")},
		validatedFile{"a.yaml", petConsumerYAML("Pet", "        type: scalar\n        name: DateTime\n")},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;petstore;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes petstore GET /pets 200",
				"property":     "$.bornAt",
				"type":         "Date",
				"declaredIn":   "a.yaml",
				"declaredType": "DateTime",
			},
		},
	}, violations)
}

func TestValidate_ConsumedObjectsOrEnumsWithDifferentNames_AreATypeConflictNamingTheTypes(t *testing.T) {
	cases := map[string]struct {
		bornAt, declaredBornAt, typeName, declaredTypeName string
	}{
		"objects": {"        type: object\n        name: Instant\n", "        type: object\n        name: DateTime\n", "object Instant", "object DateTime"},
		"enums":   {"        type: enum\n        name: Era\n        members: [BC]\n", "        type: enum\n        name: Epoch\n        members: [BC]\n", "enum Era", "enum Epoch"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			violations := validateFiles(t,
				validatedFile{"b.yaml", petConsumerYAML("PetWithInstant", tc.bornAt)},
				validatedFile{"a.yaml", petConsumerYAML("Pet", tc.declaredBornAt)},
			)

			assert.Equal(t, []violation.Violation{
				{
					ErrorCode: "resource.type_conflict",
					Path:      "consumes;petstore;rest;/pets;get;responses;200",
					Source:    "b.yaml",
					Details: map[string]any{
						"resource":     "consumes petstore GET /pets 200",
						"property":     "$.bornAt",
						"type":         tc.typeName,
						"declaredIn":   "a.yaml",
						"declaredType": tc.declaredTypeName,
					},
				},
			}, violations)
		})
	}
}

func TestValidate_ConsumedPropertyWithTheSameScalar_ReportsNothing(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petConsumerYAML("PetWithDateTime", "        type: scalar\n        name: DateTime\n")},
		validatedFile{"a.yaml", petConsumerYAML("Pet", "        type: scalar\n        name: DateTime\n")},
	)

	assert.Empty(t, violations)
}

func TestValidate_ConsumedPropertyWithDifferentArguments_IsATypeConflictNamingTheArguments(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petConsumerYAML("PetWithArguments", "        type: string\n        arguments: FormatArguments\n") +
			"  FormatArguments:\n    type: object\n    properties:\n      format:\n        type: string\n"},
		validatedFile{"a.yaml", petConsumerYAML("Pet", "        type: string\n")},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;petstore;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":          "consumes petstore GET /pets 200",
				"property":          "$.bornAt",
				"type":              "string",
				"declaredIn":        "a.yaml",
				"declaredType":      "string",
				"arguments":         "FormatArguments",
				"declaredArguments": "",
			},
		},
	}, violations)
}

func petOwnerAndVetConsumerYAML(schema, person, vetArguments string) string {
	return `contract: bidirekt
consumes:
  petstore:
    rest:
      /pets:
        get:
          responses:
            200: ` + schema + `
schemas:
  ` + schema + `:
    type: object
    properties:
      owner:
        ref: ` + person + `
        arguments: OwnerArguments
      vet:
        ref: ` + person + `
        arguments: ` + vetArguments + `
`
}

const personSchemasYAML = `contract: bidirekt
schemas:
  Person:
    type: object
    properties:
      id:
        type: string
  OwnerArguments:
    type: object
    properties:
      since:
        type: string
  ClinicArguments:
    type: object
    properties:
      clinic:
        type: string
  LicenseArguments:
    type: object
    properties:
      license:
        type: string
`

func TestValidate_ConsumedSecondRefToASchemaWithDifferentArguments_IsATypeConflictAtThatRef(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petOwnerAndVetConsumerYAML("PetSeenByLicense", "Person", "LicenseArguments")},
		validatedFile{"a.yaml", petOwnerAndVetConsumerYAML("Pet", "Person", "ClinicArguments")},
		validatedFile{"people.yaml", personSchemasYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;petstore;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":          "consumes petstore GET /pets 200",
				"property":          "$.vet",
				"type":              "object",
				"declaredIn":        "a.yaml",
				"declaredType":      "object",
				"arguments":         "LicenseArguments",
				"declaredArguments": "ClinicArguments",
			},
		},
	}, violations)
}

func TestValidate_ConsumedRefsToOneSchemaWithDifferentArguments_ReportAConflictInsideItOnce(t *testing.T) {
	violations := validateFiles(t,
		validatedFile{"b.yaml", petOwnerAndVetConsumerYAML("PetWithNumberedPerson", "NumberedPerson", "LicenseArguments") +
			"  NumberedPerson:\n    type: object\n    properties:\n      id:\n        type: integer\n"},
		validatedFile{"a.yaml", petOwnerAndVetConsumerYAML("Pet", "Person", "ClinicArguments")},
		validatedFile{"people.yaml", personSchemasYAML},
	)

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;petstore;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":     "consumes petstore GET /pets 200",
				"property":     "$.owner.id",
				"type":         "integer",
				"declaredIn":   "a.yaml",
				"declaredType": "string",
			},
		},
		{
			ErrorCode: "resource.type_conflict",
			Path:      "consumes;petstore;rest;/pets;get;responses;200",
			Source:    "b.yaml",
			Details: map[string]any{
				"resource":          "consumes petstore GET /pets 200",
				"property":          "$.vet",
				"type":              "object",
				"declaredIn":        "a.yaml",
				"declaredType":      "object",
				"arguments":         "LicenseArguments",
				"declaredArguments": "ClinicArguments",
			},
		},
	}, violations)
}

func TestValidate_UnresolvedArguments_ReportedAsAnUnresolvedRefWhereWritten(t *testing.T) {
	violations := validateFiles(t, validatedFile{"pets.yaml", `contract: bidirekt
schemas:
  Pet:
    type: object
    properties:
      reviews:
        type: array
        items:
          type: string
        arguments: ReviewsArguments
      owner:
        ref: Owner
        arguments: OwnerArguments
  Owner:
    type: string
`})

	assert.Equal(t, []violation.Violation{
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Pet;properties;owner",
			Source:    "pets.yaml",
			Details:   map[string]any{"schema": "OwnerArguments", "property": "Pet.owner"},
		},
		{
			ErrorCode: "schema.unresolved_ref",
			Path:      "schemas;Pet;properties;reviews",
			Source:    "pets.yaml",
			Details:   map[string]any{"schema": "ReviewsArguments", "property": "Pet.reviews"},
		},
	}, violations)
}
