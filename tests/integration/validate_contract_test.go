package integration_test

import (
	"encoding/json"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	validateReaderEmail    = "validate-reader@x.com"
	validateReaderPassword = "validate-reader-correct-horse"
)

type validateBreakJSON struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type validateResultJSON struct {
	Deployable         bool                                                 `json:"deployable"`
	ParticipantVersion *string                                              `json:"participantVersion"`
	Endpoints          map[string]map[string]map[string][]validateBreakJSON `json:"endpoints"`
}

type validateResponseJSON struct {
	Message     string                        `json:"message"`
	Participant string                        `json:"participant"`
	Environment string                        `json:"environment"`
	Deployable  bool                          `json:"deployable"`
	Results     map[string]validateResultJSON `json:"results"`
}

type validateFile struct {
	Source  string `json:"source"`
	Content string `json:"content"`
}

var validateTables = []string{
	"participants",
	"environments",
	"contracts",
	"contract_versions",
	"resources",
	"rest_resources",
	"resource_versions",
	"schemas",
	"schema_versions",
	"fields",
	"field_versions",
	"resource_bodies",
	"deployments",
	"compatibility_verdicts",
	"compatibility_checks",
	"compatibility_check_results",
}

const validateCatalogItemsAndStockYAML = `contract: bidirekt
provides:
  rest:
    /items:
      get:
        responses:
          200: Item
    /stock:
      get:
        responses:
          200: Stock
schemas:
  Item:
    type: object
    properties:
      id:
        type: string
  Stock:
    type: object
    properties:
      count:
        type: integer
`

const validateCatalogStockYAML = `contract: bidirekt
provides:
  rest:
    /stock:
      get:
        responses:
          200: Stock
schemas:
  Stock:
    type: object
    properties:
      count:
        type: integer
`

const validateCatalogIntegerItemsYAML = `contract: bidirekt
provides:
  rest:
    /items:
      get:
        responses:
          200: Item
schemas:
  Item:
    type: object
    properties:
      id:
        type: integer
`

const validateWebItemsYAML = `contract: bidirekt
consumes:
  catalog:
    rest:
      /items:
        get:
          responses:
            200: Item
schemas:
  Item:
    type: object
    properties:
      id:
        type: string
`

const validateWebIntegerItemsYAML = `contract: bidirekt
consumes:
  catalog:
    rest:
      /items:
        get:
          responses:
            200: Item
schemas:
  Item:
    type: object
    properties:
      id:
        type: integer
`

const validateUnknownKeyYAML = `contract: bidirekt
provides:
  message:
    items.created:
      payload: Item
`

const validateUnresolvedSchemaYAML = `contract: bidirekt
provides:
  rest:
    /items:
      get:
        responses:
          200: Missing
`

const validateSchemaWithoutTypeYAML = `contract: bidirekt
provides:
  rest:
    /items:
      get:
        responses:
          200: Item
schemas:
  Item:
    type: object
    properties:
      dimensions:
        properties:
          width:
            type: integer
      tags:
        items:
          type: string
      prices:
        values:
          type: integer
`

const validateShapeKeyBesideRefYAML = `contract: bidirekt
provides:
  rest:
    /items:
      get:
        responses:
          200: Item
schemas:
  Item:
    type: object
    properties:
      supplier:
        ref: Supplier
        type: object
        properties:
          name:
            type: string
      manufacturer:
        ref: Supplier
        optional: true
        nullable: true
        description: who makes the item
  Supplier:
    type: object
    properties:
      name:
        type: string
`

const validateObjectWithoutPropertiesYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      owner:
        type: object
      tags:
        type: object
        properties: {}
      vaccinations:
        type: object
        values:
          type: boolean
`

const validateOptionalOnANamedSchemaYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    optional: true
    properties:
      name:
        type: string
`

const validateSchemaNameWithASemicolonYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet;v2
schemas:
  Pet;v2:
    type: object
    properties:
      name:
        type: string
`

const validateColonParamEndpointYAML = `contract: bidirekt
provides:
  rest:
    "/pets/:petId":
      get:
        responses:
          200: ~
`

const validateDescriptionOutsideTheRuleYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    description: A pet, as the store sells it.
    properties:
      name:
        type: string
        description: ""
`

const validateDescriptionOutsideTheRuleResponse = `{"message":"contract validation failed","violations":[` +
	`{"code":"schema.description_syntax","path":"schemas;Pet;description","source":"api.yaml","details":{"value":"A pet, as the store sells it.","error":"must be ASCII letters and digits, with single spaces between words"},"text":[{"plain":"invalid description "},{"code":"\"A pet, as the store sells it.\""},{"plain":" at schemas Pet, must be ASCII letters and digits, with single spaces between words"}]},` +
	`{"code":"schema.description_syntax","path":"schemas;Pet;properties;name;description","source":"api.yaml","details":{"value":"","error":"must not be empty"},"text":[{"plain":"invalid description "},{"code":"\"\""},{"plain":" at schemas Pet properties name, must not be empty"}]}` +
	`]}`

func (this *IntegrationSuite) mustPostForValidate(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) validateBody(participant, environment string, files ...validateFile) string {
	body, err := json.Marshal(struct {
		Participant string         `json:"participant"`
		Environment string         `json:"environment"`
		Contracts   []validateFile `json:"contracts"`
	}{
		Participant: participant,
		Environment: environment,
		Contracts:   files,
	})
	this.Require().NoError(err)

	return string(body)
}

func (this *IntegrationSuite) validateSyntaxBody(files ...validateFile) string {
	body, err := json.Marshal(struct {
		Contracts []validateFile `json:"contracts"`
	}{
		Contracts: files,
	})
	this.Require().NoError(err)

	return string(body)
}

func (this *IntegrationSuite) validateOK(participant string, files ...validateFile) (validateResponseJSON, string) {
	status, body := this.post("/api/contracts/validate", this.validateBody(participant, "production", files...))
	this.Require().Equalf(http.StatusOK, status, "validate %s: %s", participant, body)

	var response validateResponseJSON
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	this.Equal("contract validated successfully", response.Message)
	this.Equal(participant, response.Participant)
	this.Equal("production", response.Environment)

	return response, body
}

func (this *IntegrationSuite) publishAndDeployForValidate(participant, version, content string) {
	this.mustPostForValidate("/api/contracts", this.publishBody(participant, version, contractFragment{"api.yaml", content}))
	this.mustPostForValidate("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
}

func (this *IntegrationSuite) setupForValidate(participants ...string) {
	this.mustPostForValidate("/api/environments", `{"environment":"production"}`)
	for _, participant := range participants {
		this.mustPostForValidate("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) rowCountsForValidate() map[string]int {
	counts := make(map[string]int, len(validateTables))
	for _, table := range validateTables {
		counts[table] = this.countRows(table)
	}

	return counts
}

func (this *IntegrationSuite) TestValidateContract_InvalidInput() {
	this.setupForValidate("catalog")

	file := validateFile{"api.yaml", validateCatalogStockYAML}
	cases := map[string]string{
		"unparseable body":    `{"participant":`,
		"blank participant":   this.validateBody(" ", "production", file),
		"empty participant":   this.validateBody("", "production", file),
		"empty environment":   this.validateBody("catalog", "", file),
		"empty contracts":     this.validateBody("catalog", "production"),
		"blank source":        this.validateBody("catalog", "production", validateFile{"  ", validateCatalogStockYAML}),
		"blank unknown names": this.validateBody("ghost", "nowhere", validateFile{"", ""}, validateFile{"notes.txt", "x"}),
		"blank after malformed": this.validateBody("catalog", "production",
			validateFile{"broken.yaml", "provides: {"}, validateFile{"  ", validateCatalogStockYAML}),
	}

	for name, body := range cases {
		status, response := this.post("/api/contracts/validate", body)
		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(`{"message":"contract invalid input"}`, response, name)
	}
}

func (this *IntegrationSuite) TestValidateContract_OnlyParticipantOrOnlyEnvironment_InvalidInput() {
	this.setupForValidate("catalog")

	contracts := []validateFile{{"api.yaml", validateCatalogStockYAML}}
	cases := map[string]map[string]any{
		"only participant": {"participant": "catalog", "contracts": contracts},
		"only environment": {"environment": "production", "contracts": contracts},
	}

	for name, fields := range cases {
		body, err := json.Marshal(fields)
		this.Require().NoError(err)

		status, response := this.post("/api/contracts/validate", string(body))
		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(`{"message":"contract invalid input"}`, response, name)
	}
}

func (this *IntegrationSuite) TestValidateContract_BlankParticipantAndEnvironment_InvalidInput() {
	status, body := this.post("/api/contracts/validate",
		this.validateBody(" ", " ", validateFile{"api.yaml", validateCatalogStockYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract invalid input"}`, body)
}

func (this *IntegrationSuite) TestValidateContract_PaddedParticipantOrEnvironment() {
	this.setupForValidate("catalog")

	file := validateFile{"api.yaml", validateCatalogStockYAML}
	cases := map[string]string{
		"trailing space in participant":   this.validateBody("catalog ", "production", file),
		"leading space in participant":    this.validateBody(" catalog", "production", file),
		"leading space in environment":    this.validateBody("catalog", " production", file),
		"trailing newline in environment": this.validateBody("catalog", "production\n", file),
	}

	for name, body := range cases {
		status, response := this.post("/api/contracts/validate", body)
		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(`{"message":"contract invalid input"}`, response, name)
	}
}

func (this *IntegrationSuite) TestValidateContract_ParticipantNotFoundComesBeforeDecodeError() {
	status, body := this.post("/api/contracts/validate",
		this.validateBody("ghost", "nowhere", validateFile{"notes.txt", validateCatalogStockYAML}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"participant not found"}`, body)

	status, body = this.post("/api/contracts/validate",
		this.validateBody("ghost", "nowhere", validateFile{"broken.yaml", "provides: {"}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"participant not found"}`, body)
}

func (this *IntegrationSuite) TestValidateContract_ParticipantNotFoundComesBeforeShapeViolation() {
	status, body := this.post("/api/contracts/validate",
		this.validateBody("ghost", "nowhere", validateFile{"api.yaml", validateUnknownKeyYAML}))

	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"participant not found"}`, body)
}

func (this *IntegrationSuite) TestValidateContract_EnvironmentNotFoundComesBeforeDecodeError() {
	this.setupForValidate("catalog")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("catalog", "nowhere", validateFile{"notes.txt", validateCatalogStockYAML}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"environment not found"}`, body)

	status, body = this.post("/api/contracts/validate",
		this.validateBody("catalog", "nowhere", validateFile{"broken.yaml", "provides: {"}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"environment not found"}`, body)
}

func (this *IntegrationSuite) TestValidateContract_EnvironmentNotFoundComesBeforeShapeViolation() {
	this.setupForValidate("catalog")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("catalog", "nowhere", validateFile{"api.yaml", validateUnknownKeyYAML}))

	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"environment not found"}`, body)
}

func (this *IntegrationSuite) TestValidateContract_ParticipantNotFoundComesBeforeEnvironmentNotFound() {
	status, body := this.post("/api/contracts/validate",
		this.validateBody("ghost", "nowhere", validateFile{"api.yaml", validateUnresolvedSchemaYAML}))

	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"participant not found"}`, body)
}

func (this *IntegrationSuite) TestValidateContract_EnvironmentNotFoundComesBeforeRuleViolation() {
	this.setupForValidate("catalog")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("catalog", "nowhere", validateFile{"api.yaml", validateUnresolvedSchemaYAML}))

	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"environment not found"}`, body)
}

func (this *IntegrationSuite) TestValidateContract_RuleViolation() {
	this.setupForValidate("catalog")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("catalog", "production", validateFile{"api.yaml", validateUnresolvedSchemaYAML}))
	this.Equal(http.StatusBadRequest, status)

	var response struct {
		Message    string `json:"message"`
		Violations []struct {
			Code   string `json:"code"`
			Source string `json:"source"`
		} `json:"violations"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	this.Equal("contract validation failed", response.Message)
	this.Require().Len(response.Violations, 1)
	this.Equal("schema.unresolved_name", response.Violations[0].Code)
	this.Equal("api.yaml", response.Violations[0].Source)
}

func (this *IntegrationSuite) TestValidateContract_SchemaWithoutType_Rejected() {
	this.setupForValidate("catalog")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("catalog", "production", validateFile{"api.yaml", validateSchemaWithoutTypeYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.invalid_type","path":"schemas;Item;properties;dimensions","source":"api.yaml","details":{"value":"","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"},"text":[{"plain":"missing "},{"code":"\"type\""},{"plain":" at schemas Item properties dimensions, expected one of: object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}]},`+
		`{"code":"schema.invalid_type","path":"schemas;Item;properties;prices","source":"api.yaml","details":{"value":"","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"},"text":[{"plain":"missing "},{"code":"\"type\""},{"plain":" at schemas Item properties prices, expected one of: object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}]},`+
		`{"code":"schema.invalid_type","path":"schemas;Item;properties;tags","source":"api.yaml","details":{"value":"","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"},"text":[{"plain":"missing "},{"code":"\"type\""},{"plain":" at schemas Item properties tags, expected one of: object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestValidateContract_ShapeKeyBesideRef_Rejected() {
	this.setupForValidate("catalog")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("catalog", "production", validateFile{"api.yaml", validateShapeKeyBesideRefYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.key_not_allowed","path":"schemas;Item;properties;supplier","source":"api.yaml","details":{"key":"type","type":"ref"},"text":[{"code":"\"type\""},{"plain":" is not allowed beside "},{"code":"\"ref\""},{"plain":" at schemas Item properties supplier"}]},`+
		`{"code":"schema.key_not_allowed","path":"schemas;Item;properties;supplier","source":"api.yaml","details":{"key":"properties","type":"ref"},"text":[{"code":"\"properties\""},{"plain":" is not allowed beside "},{"code":"\"ref\""},{"plain":" at schemas Item properties supplier"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestValidateContract_ObjectWithoutProperties_Rejected() {
	this.setupForValidate("pets_service")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("pets_service", "production", validateFile{"api.yaml", validateObjectWithoutPropertiesYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.object_without_properties","path":"schemas;Pet;properties;owner","source":"api.yaml","details":null,"text":[{"plain":"object schema without properties at schemas Pet properties owner, declare the keys you read, or use "},{"code":"\"type: map\""},{"plain":" with "},{"code":"\"values\""},{"plain":" if the keys vary"}]},`+
		`{"code":"schema.object_without_properties","path":"schemas;Pet;properties;tags","source":"api.yaml","details":null,"text":[{"plain":"object schema without properties at schemas Pet properties tags, declare the keys you read, or use "},{"code":"\"type: map\""},{"plain":" with "},{"code":"\"values\""},{"plain":" if the keys vary"}]},`+
		`{"code":"schema.key_not_allowed","path":"schemas;Pet;properties;vaccinations","source":"api.yaml","details":{"key":"values","type":"object"},"text":[{"code":"\"values\""},{"plain":" is not allowed on an object schema at schemas Pet properties vaccinations, use it with "},{"code":"\"type: map\""}]},`+
		`{"code":"schema.object_without_properties","path":"schemas;Pet;properties;vaccinations","source":"api.yaml","details":null,"text":[{"plain":"object schema without properties at schemas Pet properties vaccinations, declare the keys you read, or use "},{"code":"\"type: map\""},{"plain":" with "},{"code":"\"values\""},{"plain":" if the keys vary"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestValidateContract_OptionalOnANamedSchema_Rejected() {
	this.setupForValidate("pets_service")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("pets_service", "production", validateFile{"api.yaml", validateOptionalOnANamedSchemaYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.optional_not_allowed","path":"schemas;Pet","source":"api.yaml","details":{"position":"schema"},"text":[{"code":"\"optional\""},{"plain":" is not allowed on a schema at schemas Pet, mark optional the property that uses it, beside its "},{"code":"\"ref\""}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestValidateContract_SchemaNameWithASemicolon_Rejected() {
	this.setupForValidate("pets_service")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("pets_service", "production", validateFile{"api.yaml", validateSchemaNameWithASemicolonYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.name_syntax","path":"schemas;Pet;v2","source":"api.yaml","details":{"key":"Pet;v2","error":"must not contain \";\" or control characters"},"text":[{"plain":"invalid schema name "},{"code":"\"Pet;v2\""},{"plain":" at schemas, must not contain \";\" or control characters"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestValidateContract_ColonParamEndpoint_Rejected() {
	this.setupForValidate("pets_service")

	status, body := this.post("/api/contracts/validate",
		this.validateBody("pets_service", "production", validateFile{"api.yaml", validateColonParamEndpointYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"endpoint.syntax","path":"provides;rest;/pets/:petId","source":"api.yaml","details":{"key":"/pets/:petId","error":"dynamic path segments must use *","suggestion":"/pets/*"},"text":[{"plain":"invalid endpoint "},{"code":"\"/pets/:petId\""},{"plain":" in provides, write "},{"code":"\"/pets/*\""},{"plain":" (dynamic path segments must use *)"}]}`+
		`]}`, body)
}

func (this *IntegrationSuite) TestValidateContract_DescriptionOutsideTheRule_RejectedNothingStored() {
	this.setupForValidate("pets_service")
	before := this.rowCountsForValidate()

	status, body := this.post("/api/contracts/validate",
		this.validateBody("pets_service", "production", validateFile{"api.yaml", validateDescriptionOutsideTheRuleYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(validateDescriptionOutsideTheRuleResponse, body)
	this.Equal(before, this.rowCountsForValidate())
}

func (this *IntegrationSuite) TestValidateContract_Compatible() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)

	response, _ := this.validateOK("web", validateFile{"api.yaml", validateWebItemsYAML})

	this.True(response.Deployable)
	this.Require().Len(response.Results, 1)
	catalog := response.Results["catalog"]
	this.True(catalog.Deployable)
	this.Empty(catalog.Endpoints)
	this.Require().NotNil(catalog.ParticipantVersion)
	this.Equal("v1", *catalog.ParticipantVersion)
}

func (this *IntegrationSuite) TestValidateContract_IncompatibleWithDeployedProvider() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)

	response, _ := this.validateOK("web", validateFile{"api.yaml", validateWebIntegerItemsYAML})

	this.False(response.Deployable)
	this.Require().Len(response.Results, 1)
	catalog := response.Results["catalog"]
	this.False(catalog.Deployable)

	breaks := catalog.Endpoints["/items"]["get"]["200"]
	this.Require().Len(breaks, 1)
	this.Equal("property_type_mismatch", breaks[0].Reason)
}

func (this *IntegrationSuite) TestValidateContract_ConsumerOfNeverPublishedProvider() {
	this.setupForValidate("catalog", "web")

	response, _ := this.validateOK("web", validateFile{"api.yaml", validateWebItemsYAML})

	this.False(response.Deployable)
	breaks := response.Results["catalog"].Endpoints["/items"]["get"]["200"]
	this.Require().Len(breaks, 1)
	this.Equal("provider_resource_not_deployed_in_environment", breaks[0].Reason)
	this.Nil(breaks[0].Details)
}

func (this *IntegrationSuite) TestValidateContract_ConsumerOfProviderNotDeployedInEnvironment() {
	this.setupForValidate("catalog", "web")
	this.mustPostForValidate("/api/contracts",
		this.publishBody("catalog", "v1", contractFragment{"api.yaml", validateCatalogItemsAndStockYAML}))

	response, _ := this.validateOK("web", validateFile{"api.yaml", validateWebItemsYAML})

	this.False(response.Deployable)
	breaks := response.Results["catalog"].Endpoints["/items"]["get"]["200"]
	this.Require().Len(breaks, 1)
	this.Equal("provider_resource_not_deployed_in_environment", breaks[0].Reason)
}

func (this *IntegrationSuite) TestValidateContract_IgnoresPublishedButNotDeployedVersions() {
	this.setupForValidate("catalog", "web", "billing")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)
	this.mustPostForValidate("/api/contracts",
		this.publishBody("catalog", "v2", contractFragment{"api.yaml", validateCatalogIntegerItemsYAML}))
	this.mustPostForValidate("/api/contracts",
		this.publishBody("billing", "v1", contractFragment{"api.yaml", validateWebIntegerItemsYAML}))

	consumer, _ := this.validateOK("web", validateFile{"api.yaml", validateWebItemsYAML})
	this.True(consumer.Deployable)
	this.Require().NotNil(consumer.Results["catalog"].ParticipantVersion)
	this.Equal("v1", *consumer.Results["catalog"].ParticipantVersion)

	provider, _ := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogItemsAndStockYAML})
	this.True(provider.Deployable)
	this.NotContains(provider.Results, "billing")
}

func (this *IntegrationSuite) TestValidateContract_WithoutConsumesInEnvironmentWithoutConsumers() {
	this.setupForValidate("catalog")

	response, body := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogItemsAndStockYAML})

	this.True(response.Deployable)
	this.Empty(response.Results)
	this.JSONEq(`{"message":"contract validated successfully","participant":"catalog","environment":"production","deployable":true,"results":{}}`, body)
}

func (this *IntegrationSuite) TestValidateContract_StoresNothing() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)
	this.publishAndDeployForValidate("web", "v1", validateWebItemsYAML)

	before := this.rowCountsForValidate()

	compatible, _ := this.validateOK("web", validateFile{"api.yaml", validateWebItemsYAML})
	this.True(compatible.Deployable)
	this.Equal(before, this.rowCountsForValidate())

	incompatible, _ := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogIntegerItemsYAML})
	this.False(incompatible.Deployable)
	this.Equal(before, this.rowCountsForValidate())

	status, _ := this.post("/api/contracts/validate",
		this.validateBody("catalog", "production", validateFile{"api.yaml", validateUnresolvedSchemaYAML}))
	this.Equal(http.StatusBadRequest, status)
	this.Equal(before, this.rowCountsForValidate())
}

func (this *IntegrationSuite) TestValidateContract_IgnoresStoredPairVerdicts() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)
	this.publishAndDeployForValidate("web", "v1", validateWebIntegerItemsYAML)

	status, body := this.post("/api/can-i-deploy", `{"participant":"web","version":"v1","environment":"production"}`)
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().Contains(body, `"deployable":false`)
	this.Require().Equal(1, this.countRows("compatibility_verdicts"))

	response, _ := this.validateOK("web", validateFile{"api.yaml", validateWebItemsYAML})

	this.True(response.Deployable)
	this.Empty(response.Results["catalog"].Endpoints)
	this.Equal(1, this.countRows("compatibility_verdicts"))
}

func (this *IntegrationSuite) TestValidateContract_RemovedResourceStillConsumedBlocks() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)
	this.publishAndDeployForValidate("web", "v1", validateWebItemsYAML)

	response, _ := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogStockYAML})

	this.False(response.Deployable)
	this.Require().Len(response.Results, 1)
	web := response.Results["web"]
	this.False(web.Deployable)
	this.Require().NotNil(web.ParticipantVersion)
	this.Equal("v1", *web.ParticipantVersion)

	this.Require().Len(web.Endpoints, 1)
	breaks := web.Endpoints["/items"]["get"]["200"]
	this.Require().Len(breaks, 1)
	this.Equal("provider_resource_removed_but_still_consumed", breaks[0].Reason)
}

func (this *IntegrationSuite) TestValidateContract_NothingRemovedWhenParticipantIsNotDeployed() {
	this.setupForValidate("catalog", "web")
	this.mustPostForValidate("/api/contracts",
		this.publishBody("catalog", "v1", contractFragment{"api.yaml", validateCatalogItemsAndStockYAML}))
	this.publishAndDeployForValidate("web", "v1", validateWebItemsYAML)

	response, _ := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogStockYAML})

	this.True(response.Deployable)
	this.Empty(response.Results)
}

func (this *IntegrationSuite) TestValidateContract_ConsumerOfNeverOfferedResourceIsIgnored() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogStockYAML)
	this.publishAndDeployForValidate("web", "v1", validateWebItemsYAML)

	response, _ := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogStockYAML})

	this.True(response.Deployable)
	this.NotContains(response.Results, "web")
}

func (this *IntegrationSuite) TestValidateContract_ResourceAlreadyRemovedInDeployedVersionDoesNotCount() {
	this.setupForValidate("catalog", "web")
	this.mustPostForValidate("/api/contracts",
		this.publishBody("catalog", "v1", contractFragment{"api.yaml", validateCatalogItemsAndStockYAML}))
	this.publishAndDeployForValidate("catalog", "v2", validateCatalogStockYAML)
	this.publishAndDeployForValidate("web", "v1", validateWebItemsYAML)

	response, _ := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogStockYAML})

	this.True(response.Deployable)
	this.Empty(response.Results)
}

func (this *IntegrationSuite) TestValidateContract_RemovalIsMeasuredFromTheDeployedVersion() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)
	this.mustPostForValidate("/api/contracts",
		this.publishBody("catalog", "v2", contractFragment{"api.yaml", validateCatalogStockYAML}))
	this.publishAndDeployForValidate("web", "v1", validateWebItemsYAML)

	response, _ := this.validateOK("catalog", validateFile{"api.yaml", validateCatalogStockYAML})

	this.False(response.Deployable)
	breaks := response.Results["web"].Endpoints["/items"]["get"]["200"]
	this.Require().Len(breaks, 1)
	this.Equal("provider_resource_removed_but_still_consumed", breaks[0].Reason)
}

func (this *IntegrationSuite) TestValidateContract_WithoutParticipantAndEnvironment_ValidFiles() {
	cases := map[string]string{
		"provider":                        this.validateSyntaxBody(validateFile{"api.yaml", validateCatalogItemsAndStockYAML}),
		"consumer of an unknown provider": this.validateSyntaxBody(validateFile{"api.yaml", validateWebItemsYAML}),
		"empty participant and environment": this.validateBody("", "",
			validateFile{"api.yaml", validateCatalogItemsAndStockYAML}),
	}

	for name, body := range cases {
		status, response := this.post("/api/contracts/validate", body)
		this.Equal(http.StatusOK, status, name)
		this.JSONEq(`{"message":"contract validated successfully"}`, response, name)
	}
}

func (this *IntegrationSuite) TestValidateContract_WithoutParticipantAndEnvironment_InvalidFilesAnsweredAsWithBoth() {
	this.setupForValidate("catalog")

	cases := map[string]struct {
		file     validateFile
		response string
	}{
		"unsupported extension": {
			validateFile{"notes.txt", validateCatalogStockYAML},
			`{"message":"unsupported contract file: notes.txt (expected .yaml, .yml, .json, .graphql, .graphqls or .gql)"}`,
		},
		"malformed YAML": {
			validateFile{"broken.yaml", "provides: {"},
			`{"message":"malformed contract file: broken.yaml: [1:11] could not find flow mapping end token '}'\n>  1 | provides: {\n                 ^\n"}`,
		},
		"shape violation": {
			validateFile{"api.yaml", validateColonParamEndpointYAML},
			`{"message":"contract validation failed","violations":[` +
				`{"code":"endpoint.syntax","path":"provides;rest;/pets/:petId","source":"api.yaml","details":{"key":"/pets/:petId","error":"dynamic path segments must use *","suggestion":"/pets/*"},"text":[{"plain":"invalid endpoint "},{"code":"\"/pets/:petId\""},{"plain":" in provides, write "},{"code":"\"/pets/*\""},{"plain":" (dynamic path segments must use *)"}]}` +
				`]}`,
		},
		"rule violation": {
			validateFile{"api.yaml", validateUnresolvedSchemaYAML},
			`{"message":"contract validation failed","violations":[` +
				`{"code":"schema.unresolved_name","path":"provides;rest;/items;get;responses;200","source":"api.yaml","details":{"schema":"Missing","resource":"provides GET /items 200"},"text":[{"plain":"unresolved schema "},{"code":"\"Missing\""},{"plain":" referenced by provides GET /items 200"}]}` +
				`]}`,
		},
	}

	for name, testCase := range cases {
		status, withoutBoth := this.post("/api/contracts/validate", this.validateSyntaxBody(testCase.file))
		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(testCase.response, withoutBoth, name)

		status, withBoth := this.post("/api/contracts/validate", this.validateBody("catalog", "production", testCase.file))
		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(withBoth, withoutBoth, name)
	}
}

func (this *IntegrationSuite) TestValidateContract_WithoutParticipantAndEnvironment_StoresNothing() {
	this.setupForValidate("catalog", "web")
	this.publishAndDeployForValidate("catalog", "v1", validateCatalogItemsAndStockYAML)
	this.publishAndDeployForValidate("web", "v1", validateWebItemsYAML)

	before := this.rowCountsForValidate()

	status, body := this.post("/api/contracts/validate",
		this.validateSyntaxBody(validateFile{"api.yaml", validateCatalogStockYAML}))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract validated successfully"}`, body)
	this.Equal(before, this.rowCountsForValidate())

	status, _ = this.post("/api/contracts/validate",
		this.validateSyntaxBody(validateFile{"api.yaml", validateUnresolvedSchemaYAML}))
	this.Equal(http.StatusBadRequest, status)
	this.Equal(before, this.rowCountsForValidate())
}

func (this *IntegrationSuite) TestValidateContract_WithoutParticipantAndEnvironment_DescriptionOutsideTheRule_RejectedNothingStored() {
	before := this.rowCountsForValidate()

	status, body := this.post("/api/contracts/validate",
		this.validateSyntaxBody(validateFile{"api.yaml", validateDescriptionOutsideTheRuleYAML}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(validateDescriptionOutsideTheRuleResponse, body)
	this.Equal(before, this.rowCountsForValidate())
}

func (this *IntegrationSuite) TestValidateContract_WithoutParticipantAndEnvironment_ReadPermissionIsEnough() {
	this.createActiveUser(validateReaderEmail, model.PermissionRead, validateReaderPassword)
	token := this.signInToApi(validateReaderEmail, validateReaderPassword)

	status, _, body := this.postWithToken("/api/contracts/validate", token,
		this.validateSyntaxBody(validateFile{"api.yaml", validateCatalogStockYAML}))

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract validated successfully"}`, body)
}
