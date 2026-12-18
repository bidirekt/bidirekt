package integration_test

import (
	"context"
	"net/http"
)

const petsServiceParticipantBody = `{"participant":"pets_service"}`

const contractBody = `{
  "contract": "bidirekt",
  "provides": {
    "rest": {
      "/pets": {
        "get": {
          "responses": {
            "200": "Pet"
          }
        }
      }
    }
  },
  "schemas": {
    "Pet": {
      "type": "object",
      "properties": {
        "id": { "type": "string" },
        "name": { "type": "string" }
      }
    }
  }
}`

const contractBodyAlt = `{
  "contract": "bidirekt",
  "provides": {
    "rest": {
      "/pets": {
        "get": {
          "responses": {
            "200": "Pet"
          }
        }
      }
    }
  },
  "schemas": {
    "Pet": {
      "type": "object",
      "properties": {
        "id": { "type": "integer" },
        "name": { "type": "string" }
      }
    }
  }
}`

const contractBodyBadServiceName = `{
  "contract": "bidirekt",
  "consumes": {
    "Payments-API": {
      "rest": {
        "/invoices": {
          "get": {
            "responses": {
              "200": "Invoice"
            }
          }
        }
      }
    }
  },
  "schemas": {
    "Invoice": {
      "type": "object",
      "properties": {
        "id": { "type": "string" }
      }
    }
  }
}`

const contractBodyNULEndpoint = `contract: bidirekt
provides:
  rest:
    "/a\0b":
      get:
        responses:
          200: ~
`

const contractBodyParamEndpoint = `{
  "contract": "bidirekt",
  "provides": {
    "rest": {
      "/users/{userId}": {
        "get": {
          "responses": {
            "200": "User"
          }
        }
      }
    }
  },
  "schemas": {
    "User": {
      "type": "object",
      "properties": {
        "id": { "type": "string" }
      }
    }
  }
}`

const contractBodyColonParamEndpoint = `contract: bidirekt
provides:
  rest:
    "/pets/:petId":
      get:
        responses:
          200: ~
`

const contractBodyEndpointsFragment = `{
  "contract": "bidirekt",
  "provides": {
    "rest": {
      "/pets": {
        "get": {
          "responses": {
            "200": "Pet"
          }
        }
      }
    }
  }
}`

const contractBodySchemasFragment = `{
  "contract": "bidirekt",
  "schemas": {
    "Pet": {
      "type": "object",
      "properties": {
        "id": { "type": "string" },
        "name": { "type": "string" }
      }
    }
  }
}`

const petsEndpointsYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pets
`

const petsSchemasYAML = `contract: bidirekt
schemas:
  Pets:
    type: array
    items:
      ref: Pet
  Pet:
    type: object
    properties:
      petId:
        type: integer
`

const storeEndpointsYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      delete:
        responses:
          204: Pets
`

const storeTrailingSlashYAML = `contract: bidirekt
provides:
  rest:
    /pets/:
      get:
        responses:
          200: Pets
`

const billingSchemasYAML = `contract: bidirekt
schemas:
  Pet:
    type: object
    properties:
      petId:
        type: integer
`

const petsRequestAndCreatedYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      post:
        request: Pets
        responses:
          201: Pets
`

const petsNotFoundOnlyYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      post:
        responses:
          404: Pets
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

const invoicesSchemasYAML = `contract: bidirekt
schemas:
  Invoice:
    type: object
    properties:
      total:
        type: integer
`

func (this *IntegrationSuite) TestHappyPath_PublishContract() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBody}))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(1, this.countRows("contracts"))
	this.Equal(1, this.countRows("contract_versions"))
	this.Equal(1, this.countRows("resources"))
	this.GreaterOrEqual(this.countRows("fields"), 1)

	var version string
	err := this.Pool.QueryRow(context.Background(),
		"SELECT version FROM contract_versions LIMIT 1",
	).Scan(&version)
	this.Require().NoError(err)
	this.Equal("1", version)
}

func (this *IntegrationSuite) TestPublish_SameVersionSameContent_Returns200NoNewRow() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, _ = this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBody}))
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBody}))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(1, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublish_SameVersionDifferentContent_Returns409() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, _ = this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBody}))
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBodyAlt}))
	this.Equal(http.StatusConflict, status)
	this.JSONEq(`{"message":"contract version already exists with different content"}`, body)

	this.Equal(1, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_MissingContracts() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", `{"participant":"pets_service","version":"a1b2c3d"}`)
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract invalid input"}`, body)
}

func (this *IntegrationSuite) TestPublishContract_EmptyContracts() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", `{"participant":"pets_service","version":"a1b2c3d","contracts":[]}`)
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract invalid input"}`, body)
}

func (this *IntegrationSuite) TestPublishContract_BlankParticipant() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	for _, participant := range []string{"", "   "} {
		status, body := this.post("/api/contracts", this.publishBody(participant, "1", contractFragment{"api.yaml", contractBody}))
		this.Equal(http.StatusBadRequest, status)
		this.JSONEq(`{"message":"contract invalid input"}`, body)
	}
}

func (this *IntegrationSuite) TestPublishContract_PaddedParticipant() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	cases := map[string]string{
		"trailing space in participant": this.publishBody("pets_service ", "1", contractFragment{"api.yaml", contractBody}),
		"leading space in participant":  this.publishBody(" pets_service", "1", contractFragment{"api.yaml", contractBody}),
	}

	for name, body := range cases {
		status, response := this.post("/api/contracts", body)
		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(`{"message":"contract invalid input"}`, response, name)
	}

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_VersionWithWhitespaceOrAControlCharacter() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	cases := map[string]string{
		" 1.0.0":   `{"message":"version \" 1.0.0\" has whitespace or a control character"}`,
		"1.0 beta": `{"message":"version \"1.0 beta\" has whitespace or a control character"}`,
		"1.0\n2":   `{"message":"version \"1.0\\n2\" has whitespace or a control character"}`,
		"1.0\t":    `{"message":"version \"1.0\\t\" has whitespace or a control character"}`,
	}

	for version, message := range cases {
		status, body := this.post("/api/contracts", this.publishBody("pets_service", version, contractFragment{"api.yaml", contractBody}))
		this.Equal(http.StatusBadRequest, status, version)
		this.JSONEq(message, body, version)
	}

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_VersionWithBuildMetadata() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1.0.0+build.5", contractFragment{"api.yaml", contractBody}))
	this.Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) TestPublishContract_BlankSource() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"  ", contractBody}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract invalid input"}`, body)
}

func (this *IntegrationSuite) TestPublishContract_UnsupportedExtension() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"notes.txt", contractBody}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"unsupported contract file: notes.txt (expected .yaml, .yml, .json, .graphql, .graphqls or .gql)"}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_MalformedYAML() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"broken.yaml", "provides: {"}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"malformed contract file: broken.yaml: [1:11] could not find flow mapping end token '}'\n>  1 | provides: {\n                 ^\n"}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_YAMLWithoutTheMarker_IsNotAContractFile() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", "provides:\n  rest:\n    /pets:\n      get:\n        responses:\n          200: ~\n"},
		contractFragment{"empty.yml", ""},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"file.unrecognized","path":"","source":"api.yaml","details":{"expected":["openapi: 3.x"]}},`+
		`{"code":"file.unrecognized","path":"","source":"empty.yml","details":{"expected":["openapi: 3.x"]}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_JSONWithTheMarker_IsNotAContractFile() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.json", contractBody}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"file.unrecognized","path":"","source":"api.json","details":{"expected":["openapi: 3.x"]}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_OpenAPIJSON_IsAccepted() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	openapi := `{"openapi": "3.1.0", "paths": {"/pets": {"get": {"responses": {"204": {"description": "none"}}}}}}`

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"openapi.json", openapi}))
	this.Equal(http.StatusOK, status, body)

	this.Equal(1, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_CommitHashVersion() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "a1b2c3d4e5f6", contractFragment{"api.yaml", contractBody}))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	var version string
	err := this.Pool.QueryRow(context.Background(),
		"SELECT version FROM contract_versions LIMIT 1",
	).Scan(&version)
	this.Require().NoError(err)
	this.Equal("a1b2c3d4e5f6", version)
}

func (this *IntegrationSuite) TestPublishContract_ParamEndpoint_RejectedNothingStored() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBodyParamEndpoint}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"endpoint.syntax","path":"provides;rest;/users/{userId}","source":"api.yaml","details":{"key":"/users/{userId}","error":"dynamic path segments must use *","suggestion":"/users/*"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_ColonParamEndpoint_RejectedNothingStored() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBodyColonParamEndpoint}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"endpoint.syntax","path":"provides;rest;/pets/:petId","source":"api.yaml","details":{"key":"/pets/:petId","error":"dynamic path segments must use *","suggestion":"/pets/*"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_EndpointWithNUL_RejectedNothingStored() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBodyNULEndpoint}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"endpoint.syntax","path":"provides;rest;/a\u0000b","source":"api.yaml","details":{"key":"/a\u0000b","error":"malformed path"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_BadServiceName_RejectedNothingStored() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1", contractFragment{"api.yaml", contractBodyBadServiceName}))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"service.name_syntax","path":"consumes;Payments-API","source":"api.yaml","details":{"key":"Payments-API","error":"must be lowercase letters and digits, words joined by _ or -"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

const propertyNameWithASemicolonYAML = `contract: bidirekt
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
      user;name:
        type: string
`

func (this *IntegrationSuite) TestPublishContract_PropertyNameWithASemicolon_RejectedNothingStored() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", propertyNameWithASemicolonYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"property.name_syntax","path":"schemas;Pet;properties;user;name","source":"api.yaml","details":{"key":"user;name","error":"must not contain \";\" or control characters"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

const descriptionOutsideTheRuleYAML = `contract: bidirekt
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

func (this *IntegrationSuite) TestPublishContract_DescriptionOutsideTheRule_RejectedNothingStored() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", descriptionOutsideTheRuleYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.description_syntax","path":"schemas;Pet;description","source":"api.yaml","details":{"value":"A pet, as the store sells it.","error":"must be ASCII letters and digits, with single spaces between words"}},`+
		`{"code":"schema.description_syntax","path":"schemas;Pet;properties;name;description","source":"api.yaml","details":{"value":"","error":"must not be empty"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_UnknownParticipant() {
	status, body := this.post("/api/contracts", this.publishBody("ghost_service", "1", contractFragment{"api.yaml", contractBody}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"contract participant not found"}`, body)
}

func (this *IntegrationSuite) TestPublishContract_RefCrossesFragments() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsEndpointsYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
	))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(1, this.countRows("resources"))

	rows, err := this.Pool.Query(context.Background(),
		`SELECT schemas.name || '.' || fields.path FROM fields JOIN schemas ON schemas.id = fields.schema_id
		  ORDER BY schemas.name || '.' || fields.path COLLATE "C"`)
	this.Require().NoError(err)
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var path string
		this.Require().NoError(rows.Scan(&path))
		paths = append(paths, path)
	}
	this.Equal([]string{"Pet.", "Pet.petId", "Pets.", "Pets.[]"}, paths)
}

func (this *IntegrationSuite) TestPublishContract_FragmentWithOnlyTheMarkerContributesNothing() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, _ = this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsEndpointsYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
		contractFragment{"empty.yaml", "contract: bidirekt\n"},
	))
	this.Equal(http.StatusOK, status)

	this.Equal(1, this.countRows("resources"))
}

func (this *IntegrationSuite) TestPublishContract_DifferentMethodsSamePath_Merge() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsEndpointsYAML},
		contractFragment{"store.yaml", storeEndpointsYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
	))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(2, this.countRows("resources"))
}

func (this *IntegrationSuite) TestPublishContract_RequestInOneFragmentStatusInAnother_Merge() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsRequestAndCreatedYAML},
		contractFragment{"errors.yaml", petsNotFoundOnlyYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
	))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(3, this.countRows("resources"))
}

func (this *IntegrationSuite) TestPublishContract_DuplicateResponseResource_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsEndpointsYAML},
		contractFragment{"store.yaml", petsEndpointsYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"resource.duplicate","path":"provides;rest;/pets;get;responses;200","source":"store.yaml","details":{"resource":"provides GET /pets 200","declaredIn":"pets.yaml","declaredAt":"provides;rest;/pets;get;responses;200"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
	this.Equal(0, this.countRows("resources"))
}

func (this *IntegrationSuite) TestPublishContract_DuplicateRequestResource_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsRequestAndCreatedYAML},
		contractFragment{"store.yaml", petsRequestAndCreatedYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"resource.duplicate","path":"provides;rest;/pets;post;request","source":"store.yaml","details":{"resource":"provides POST /pets request","declaredIn":"pets.yaml","declaredAt":"provides;rest;/pets;post;request"}},`+
		`{"code":"resource.duplicate","path":"provides;rest;/pets;post;responses;201","source":"store.yaml","details":{"resource":"provides POST /pets 201","declaredIn":"pets.yaml","declaredAt":"provides;rest;/pets;post;responses;201"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_IdenticalConsumedResourceInTwoFiles_MergesQuietly() {
	status, _ := this.post("/api/participants", `{"participant":"front"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("front", "1",
		contractFragment{"a.yaml", invoicesConsumerYAML},
		contractFragment{"b.yaml", invoicesConsumerYAML},
		contractFragment{"schemas.yaml", invoicesSchemasYAML},
	))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(1, this.countRows("contracts"))
	this.Equal(1, this.countRows("resources"))
}

func (this *IntegrationSuite) TestPublishContract_TrailingSlashCountsAsDuplicate() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsEndpointsYAML},
		contractFragment{"store.yaml", storeTrailingSlashYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"resource.duplicate","path":"provides;rest;/pets/;get;responses;200","source":"store.yaml","details":{"resource":"provides GET /pets 200","declaredIn":"pets.yaml","declaredAt":"provides;rest;/pets;get;responses;200"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_DuplicateSchema_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"pets.yaml", petsEndpointsYAML},
		contractFragment{"schemas.yaml", petsSchemasYAML},
		contractFragment{"billing.yaml", billingSchemasYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.duplicate","path":"schemas;Pet","source":"schemas.yaml","details":{"schema":"Pet","declaredIn":"billing.yaml"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_SameContentSplitInFragments_AliasesTheSnapshot() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, _ = this.post("/api/contracts", this.publishBody("pets_service", "v42", contractFragment{"api.yaml", contractBody}))
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "v43",
		contractFragment{"endpoints.yaml", contractBodyEndpointsFragment},
		contractFragment{"schemas.yaml", contractBodySchemasFragment},
	))
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	this.Equal(1, this.countRows("contracts"))
	this.Equal(2, this.countRows("contract_versions"))
}

const arrayWithoutItemsYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pets
schemas:
  Pets:
    type: array
`

const duplicateEndpointYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pets
    /pets/:
      get:
        responses:
          200: Pets
`

const duplicateEndpointSchemasYAML = `contract: bidirekt
schemas:
  Pets:
    type: array
    items:
      type: string
`

const manyViolationsYAML = `contract: bidirekt
provides:
  rest:
    /users/*/{orderId}:
      get:
        responses:
          200: Order
    /pets:
      get:
        responses:
          200: Missing
`

const invalidSchemaTypesYAML = `contract: bidirekt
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
      id:
        type: strng
      tags:
        type: array
        items: {}
`

const invalidStatusCodesYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          -1: Pet
          999: Pet
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
`

const schemaWithoutTypeYAML = `contract: bidirekt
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
        properties:
          name:
            type: string
      tags:
        items:
          type: string
      vaccinations:
        values:
          type: string
`

const shapeKeyBesideRefYAML = `contract: bidirekt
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
        ref: Person
        type: object
        properties:
          name:
            type: string
      walker:
        ref: Person
        optional: true
        nullable: true
        description: who walks the pet
  Person:
    type: object
    properties:
      name:
        type: string
`

func (this *IntegrationSuite) TestPublishContract_InvalidSchemaType_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", invalidSchemaTypesYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.invalid_type","path":"schemas;Pet;properties;id;type","source":"api.yaml","details":{"value":"strng","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}},`+
		`{"code":"schema.invalid_type","path":"schemas;Pet;properties;tags;items","source":"api.yaml","details":{"value":"","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_SchemaWithoutType_Rejected() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", schemaWithoutTypeYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.invalid_type","path":"schemas;Pet;properties;owner","source":"api.yaml","details":{"value":"","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}},`+
		`{"code":"schema.invalid_type","path":"schemas;Pet;properties;tags","source":"api.yaml","details":{"value":"","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}},`+
		`{"code":"schema.invalid_type","path":"schemas;Pet;properties;vaccinations","source":"api.yaml","details":{"value":"","allowed":"object, array, map, string, integer, float, number, boolean, enum, union, any, scalar"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_ShapeKeyBesideRef_Rejected() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", shapeKeyBesideRefYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.key_not_allowed","path":"schemas;Pet;properties;owner","source":"api.yaml","details":{"key":"type","type":"ref"}},`+
		`{"code":"schema.key_not_allowed","path":"schemas;Pet;properties;owner","source":"api.yaml","details":{"key":"properties","type":"ref"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

const mapWithoutValuesYAML = `contract: bidirekt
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
      vaccinations:
        type: map
`

const objectWithoutPropertiesYAML = `contract: bidirekt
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

const keyOfAnotherTypeYAML = `contract: bidirekt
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
      name:
        type: string
        items:
          type: string
      vaccinations:
        type: object
        properties:
          rabies:
            type: boolean
        values:
          type: boolean
`

const optionalOnItemsYAML = `contract: bidirekt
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
      tags:
        type: array
        items:
          type: string
          optional: true
`

func (this *IntegrationSuite) TestPublishContract_MapWithoutValues_Rejected() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", mapWithoutValuesYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.map_without_values","path":"schemas;Pet;properties;vaccinations","source":"api.yaml","details":null}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_ObjectWithoutProperties_Rejected() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", objectWithoutPropertiesYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.object_without_properties","path":"schemas;Pet;properties;owner","source":"api.yaml","details":null},`+
		`{"code":"schema.object_without_properties","path":"schemas;Pet;properties;tags","source":"api.yaml","details":null},`+
		`{"code":"schema.key_not_allowed","path":"schemas;Pet;properties;vaccinations","source":"api.yaml","details":{"key":"values","type":"object"}},`+
		`{"code":"schema.object_without_properties","path":"schemas;Pet;properties;vaccinations","source":"api.yaml","details":null}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_KeyOfAnotherType_Rejected() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", keyOfAnotherTypeYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.key_not_allowed","path":"schemas;Pet;properties;name","source":"api.yaml","details":{"key":"items","type":"string"}},`+
		`{"code":"schema.key_not_allowed","path":"schemas;Pet;properties;vaccinations","source":"api.yaml","details":{"key":"values","type":"object"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_OptionalOnItems_Rejected() {
	status, _ := this.post("/api/participants", `{"participant":"pets_service"}`)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", optionalOnItemsYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.optional_not_allowed","path":"schemas;Pet;properties;tags;items","source":"api.yaml","details":{"position":"items"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_StatusCodeOutOfRange_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", invalidStatusCodesYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"status.out_of_range","path":"provides;rest;/pets;get;responses;-1","source":"api.yaml","details":{"key":"-1","error":"must be between 100 and 599"}},`+
		`{"code":"status.out_of_range","path":"provides;rest;/pets;get;responses;999","source":"api.yaml","details":{"key":"999","error":"must be between 100 and 599"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

const unquotedLeadingZeroStatusYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          0404: Pet
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
`

func (this *IntegrationSuite) TestPublishContract_UnquotedStatusWithLeadingZero_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", unquotedLeadingZeroStatusYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"status.out_of_range","path":"provides;rest;/pets;get;responses;0404","source":"api.yaml","details":{"key":"0404","error":"must be between 100 and 599"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_ArrayWithoutItems_RejectedBrokerStaysUp() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", arrayWithoutItemsYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"schema.array_without_items","path":"schemas;Pets","source":"api.yaml","details":null}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))

	status, _ = this.post("/api/participants", `{"participant":"still_alive"}`)
	this.Equal(http.StatusOK, status)
}

func (this *IntegrationSuite) TestPublishContract_BothProvidedSpellingsInOneFile_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", duplicateEndpointYAML},
		contractFragment{"schemas.yaml", duplicateEndpointSchemasYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"resource.duplicate","path":"provides;rest;/pets/;get;responses;200","source":"api.yaml","details":{"resource":"provides GET /pets 200","declaredIn":"api.yaml","declaredAt":"provides;rest;/pets;get;responses;200"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_ShapeViolation_ReportedBeforeContextualRules() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", manyViolationsYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"endpoint.syntax","path":"provides;rest;/users/*/{orderId}","source":"api.yaml","details":{"key":"/users/*/{orderId}","error":"dynamic path segments must use *","suggestion":"/users/*/*"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

const unknownMethodYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      options:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
`

const messageBlockYAML = `contract: bidirekt
provides:
  message:
    pets.created:
      payload: Pet
  rest:
    /pets:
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

const scalarMethodYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get: text
`

const anchoredSchemasYAML = `contract: bidirekt
schemas:
  Pet: &pet
    type: object
    properties:
      id:
        type: string
  Owner: *pet
`

const multiDocumentYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
---
schemas:
  Pet:
    type: object
    properties:
      id:
        type: string
`

const parentAndNestedEndpointsOutOfRangeYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          999: Pet
    /pets/*:
      get:
        responses:
          999: Pet
`

const parentEndpointOutOfRangeYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          999: Pet
`

func (this *IntegrationSuite) TestPublishContract_UnknownMethod_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", unknownMethodYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"key.unknown","path":"provides;rest;/pets;options","source":"api.yaml","details":{"key":"options"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_MessageBlock_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", messageBlockYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"key.unknown","path":"provides;message","source":"api.yaml","details":{"key":"message"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_ScalarMethod_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", scalarMethodYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"value.invalid_kind","path":"provides;rest;/pets;get","source":"api.yaml","details":{"expected":"mapping","got":"string"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_AnchorsAndAliases_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"schemas.yaml", anchoredSchemasYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"malformed contract file: schemas.yaml: anchors and aliases are not supported"}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_MultipleDocuments_Rejected() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"api.yaml", multiDocumentYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"malformed contract file: api.yaml: multiple documents are not supported"}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_ShapeViolations_KeepDocumentOrderPerSource() {
	status, _ := this.post("/api/participants", petsServiceParticipantBody)
	this.Require().Equal(http.StatusOK, status)

	status, body := this.post("/api/contracts", this.publishBody("pets_service", "1",
		contractFragment{"b.yaml", parentEndpointOutOfRangeYAML},
		contractFragment{"a.yaml", parentAndNestedEndpointsOutOfRangeYAML},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"status.out_of_range","path":"provides;rest;/pets;get;responses;999","source":"a.yaml","details":{"key":"999","error":"must be between 100 and 599"}},`+
		`{"code":"status.out_of_range","path":"provides;rest;/pets/*;get;responses;999","source":"a.yaml","details":{"key":"999","error":"must be between 100 and 599"}},`+
		`{"code":"status.out_of_range","path":"provides;rest;/pets;get;responses;999","source":"b.yaml","details":{"key":"999","error":"must be between 100 and 599"}}`+
		`]}`, body)

	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_BlankSourceInAnyFile_ReportedBeforeUnknownParticipant() {
	status, body := this.post("/api/contracts", this.publishBody("ghost_service", "1",
		contractFragment{"broken.yaml", "provides: {"},
		contractFragment{"  ", contractBody},
	))
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract invalid input"}`, body)
}

func (this *IntegrationSuite) TestPublishContract_UnknownParticipant_ReportedBeforeDecodeError() {
	status, body := this.post("/api/contracts", this.publishBody("ghost_service", "1", contractFragment{"notes.txt", contractBody}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"contract participant not found"}`, body)

	status, body = this.post("/api/contracts", this.publishBody("ghost_service", "1", contractFragment{"broken.yaml", "provides: {"}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"contract participant not found"}`, body)
}

func (this *IntegrationSuite) TestPublishContract_UnknownParticipant_ReportedBeforeShapeViolation() {
	status, body := this.post("/api/contracts", this.publishBody("ghost_service", "1", contractFragment{"api.yaml", contractBodyParamEndpoint}))
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"contract participant not found"}`, body)
}
