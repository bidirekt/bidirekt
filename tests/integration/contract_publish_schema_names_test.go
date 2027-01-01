package integration_test

import (
	"net/http"
)

const namesParticipantBody = `{"participant":"names_service"}`

const namesEndpointsYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pets
`

const namesRequestYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      post:
        request: Pet
`

const namesConsumerYAML = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        get:
          responses:
            200: Pets
`

const namesConsumerRequestYAML = `contract: bidirekt
consumes:
  payments:
    rest:
      /invoices:
        post:
          request: Pet
`

const namesDanglingSchemaYAML = `contract: bidirekt
schemas:
  Invoice:
    type: object
    properties:
      payment:
        ref: Payment
`

const namesDanglingMapValuesYAML = `contract: bidirekt
schemas:
  Pets:
    type: map
    values:
      ref: Pet
`

const namesDanglingRefBesideOptionalNullableAndDescriptionYAML = `contract: bidirekt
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
      walker:
        ref: Person
        optional: true
        nullable: true
        description: who walks the pet
`

const namesResolvedSchemasYAML = `contract: bidirekt
schemas:
  Invoice:
    type: object
    properties:
      payment:
        ref: Payment
  Payment:
    type: object
    properties:
      total:
        type: integer
`

const namesCyclicSchemasYAML = `contract: bidirekt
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

const namesCyclicEndpointsYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
`

const namesSingleFileJSON = `{
  "contract": "bidirekt",
  "provides": {
    "rest": {
      "/pets": {
        "get": {
          "responses": { "200": "Nonexistent" }
        }
      }
    }
  },
  "schemas": {
    "Pet": { "type": "object", "properties": { "id": { "type": "string" } } }
  }
}`

func (this *IntegrationSuite) TestPublishContract_UnresolvedResponseSchema_MultipleFragments() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"pets.yaml", namesEndpointsYAML},
		contractFragment{"schemas.yaml", namesResolvedSchemasYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_name","path":"provides;rest;/pets;get;responses;200","source":"pets.yaml","details":{"schema":"Pets","resource":"provides GET /pets 200"},"text":[{"plain":"unresolved schema "},{"code":"\"Pets\""},{"plain":" referenced by provides GET /pets 200"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnresolvedResponseSchema_SingleFile() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"api.yaml", namesSingleFileJSON},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_name","path":"provides;rest;/pets;get;responses;200","source":"api.yaml","details":{"schema":"Nonexistent","resource":"provides GET /pets 200"},"text":[{"plain":"unresolved schema "},{"code":"\"Nonexistent\""},{"plain":" referenced by provides GET /pets 200"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnresolvedRequestSchema() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"pets.yaml", namesRequestYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_name","path":"provides;rest;/pets;post;request","source":"pets.yaml","details":{"schema":"Pet","resource":"provides POST /pets request"},"text":[{"plain":"unresolved schema "},{"code":"\"Pet\""},{"plain":" referenced by provides POST /pets request"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnresolvedConsumedResponseSchema() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"a.yaml", namesConsumerYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_name","path":"consumes;payments;rest;/invoices;get;responses;200","source":"a.yaml","details":{"schema":"Pets","resource":"consumes payments GET /invoices 200"},"text":[{"plain":"unresolved schema "},{"code":"\"Pets\""},{"plain":" referenced by consumes payments GET /invoices 200"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnresolvedConsumedRequestSchema() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"a.yaml", namesConsumerRequestYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_name","path":"consumes;payments;rest;/invoices;post;request","source":"a.yaml","details":{"schema":"Pet","resource":"consumes payments POST /invoices request"},"text":[{"plain":"unresolved schema "},{"code":"\"Pet\""},{"plain":" referenced by consumes payments POST /invoices request"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnresolvedRefInUnreachedSchema() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"pets.yaml", namesEndpointsYAML},
		contractFragment{"billing.yaml", namesDanglingSchemaYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_ref","path":"schemas;Invoice;properties;payment","source":"billing.yaml","details":{"schema":"Payment","property":"Invoice.payment"},"text":[{"plain":"unresolved ref "},{"code":"\"Payment\""},{"plain":" in Invoice.payment"}]},`+
		`{"code":"schema.unresolved_name","path":"provides;rest;/pets;get;responses;200","source":"pets.yaml","details":{"schema":"Pets","resource":"provides GET /pets 200"},"text":[{"plain":"unresolved schema "},{"code":"\"Pets\""},{"plain":" referenced by provides GET /pets 200"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnresolvedRefUnderMapValues() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"pets.yaml", namesEndpointsYAML},
		contractFragment{"schemas.yaml", namesDanglingMapValuesYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_ref","path":"schemas;Pets;values","source":"schemas.yaml","details":{"schema":"Pet","property":"Pets{}"},"text":[{"plain":"unresolved ref "},{"code":"\"Pet\""},{"plain":" in Pets{}"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnresolvedRefBesideOptionalNullableAndDescription() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"pets.yaml", namesDanglingRefBesideOptionalNullableAndDescriptionYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.unresolved_ref","path":"schemas;Pet;properties;walker","source":"pets.yaml","details":{"schema":"Person","property":"Pet.walker"},"text":[{"plain":"unresolved ref "},{"code":"\"Person\""},{"plain":" in Pet.walker"}]}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_CyclicSchema_Accepted() {
	status, _ := this.post("/api/participants", namesParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("names_service", "1",
		contractFragment{"pets.yaml", namesCyclicEndpointsYAML},
		contractFragment{"schemas.yaml", namesCyclicSchemasYAML},
	))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(1, this.countRows("contracts"))
	this.Equal(2, this.countRows("schemas"))
}
