package integration_test

import (
	"encoding/json"
	"net/http"
)

const listProviderSDL = `type Query {
  pet(id: ID, name: String): Pet!
}

type Mutation {
  adoptPet(id: ID): Pet!
  deletePet: Boolean!
}

type Pet {
  name: String!
}
`

const listConsumerInOneFile = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet:
          arguments: [PetArgs, PetByNameArgs]
          returns: [MaybePet, Pet]
      mutation:
        adoptPet:
          arguments: [~, PetArgs]
          returns: Pet
        deletePet:
          returns: [Boolean, BooleanOrNull]
schemas:
  Pet: {type: object, properties: {name: {type: string}}}
  PetArgs: {type: object, properties: {id: {type: string}}}
  PetByNameArgs: {type: object, properties: {name: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Boolean: {type: boolean}
  BooleanOrNull: {type: boolean, nullable: true}
`

const listConsumerFirstFile = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
      mutation:
        adoptPet: {returns: Pet}
        deletePet: {returns: Boolean}
schemas:
  Pet: {type: object, properties: {name: {type: string}}}
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Boolean: {type: boolean}
`

const listConsumerSecondFile = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetByNameArgs, returns: Pet}
      mutation:
        adoptPet: {arguments: PetArgs, returns: Pet}
        deletePet: {returns: BooleanOrNull}
schemas:
  PetByNameArgs: {type: object, properties: {name: {type: string}}}
  BooleanOrNull: {type: boolean, nullable: true}
`

const listConsumerReadingAMissingField = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet:
          arguments: [PetArgs, ~]
          returns: [PetName, PetId]
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  PetName: {type: object, nullable: true, properties: {name: {type: string}}}
  PetId: {type: object, nullable: true, properties: {id: {type: string}}}
`

const listConsumerReadingAMissingFieldFirstFile = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: PetName}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  PetName: {type: object, nullable: true, properties: {name: {type: string}}}
`

const listConsumerReadingAMissingFieldSecondFile = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {returns: PetId}
schemas:
  PetId: {type: object, nullable: true, properties: {id: {type: string}}}
`

type listCheckResponse struct {
	Deployable bool            `json:"deployable"`
	Results    json.RawMessage `json:"results"`
}

func (this *IntegrationSuite) deployListProvider() {
	for _, request := range [][2]string{
		{"/api/environments", `{"environment":"production"}`},
		{"/api/participants", `{"participant":"petstore_api"}`},
		{"/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"schema.graphqls", listProviderSDL})},
		{"/api/deployments", `{"participant":"petstore_api","version":"1.0.0","environment":"production"}`},
		{"/api/participants", `{"participant":"petstore_web"}`},
	} {
		status, response := this.post(request[0], request[1])
		this.Require().Equalf(http.StatusOK, status, "POST %s: %s", request[0], response)
	}
}

func (this *IntegrationSuite) publishAndCheckList(version string, contracts ...contractFragment) listCheckResponse {
	status, response := this.post("/api/contracts", this.publishBody("petstore_web", version, contracts...))
	this.Require().Equal(http.StatusOK, status, response)

	status, response = this.post("/api/can-i-deploy", `{"participant":"petstore_web","version":"`+version+`","environment":"production"}`)
	this.Require().Equal(http.StatusOK, status, response)

	var checked listCheckResponse
	this.Require().NoError(json.Unmarshal([]byte(response), &checked))

	return checked
}

func (this *IntegrationSuite) TestCanIDeploy_AGraphQLListOfReadings_IsDeployableLikeTheSameReadingsInTwoFiles() {
	this.deployListProvider()

	inOneFile := this.publishAndCheckList("1.0.0", contractFragment{"web.yaml", listConsumerInOneFile})
	inTwoFiles := this.publishAndCheckList("2.0.0",
		contractFragment{"a.yaml", listConsumerFirstFile},
		contractFragment{"b.yaml", listConsumerSecondFile},
	)

	this.True(inOneFile.Deployable)
	this.True(inTwoFiles.Deployable)
	this.JSONEq(`{"petstore_api": {"deployable": true, "participantVersion": "1.0.0"}}`, string(inOneFile.Results))
	this.JSONEq(string(inTwoFiles.Results), string(inOneFile.Results))
}

func (this *IntegrationSuite) TestCanIDeploy_AGraphQLListEntryReadingAMissingField_BreaksLikeTheSameReadingInTwoFiles() {
	this.deployListProvider()

	inOneFile := this.publishAndCheckList("1.0.0", contractFragment{"web.yaml", listConsumerReadingAMissingField})
	inTwoFiles := this.publishAndCheckList("2.0.0",
		contractFragment{"a.yaml", listConsumerReadingAMissingFieldFirstFile},
		contractFragment{"b.yaml", listConsumerReadingAMissingFieldSecondFile},
	)

	this.False(inOneFile.Deployable)
	this.False(inTwoFiles.Deployable)
	this.JSONEq(`{"petstore_api": {
		"deployable": false,
		"participantVersion": "1.0.0",
		"operations": {"query": {"pet": {"returns": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"consumerName": "petstore_web", "providerName": "petstore_api", "property": "$.id", "propertyType": "String!", "consumerField": "PetId.id"}}
		]}}}
	}}`, string(inOneFile.Results))
	this.JSONEq(string(inTwoFiles.Results), string(inOneFile.Results))
}

func (this *IntegrationSuite) TestPublishContract_GraphQLListEntriesThatDisagreeOnAPropertyType_AreATypeConflict() {
	status, response := this.post("/api/participants", `{"participant":"petstore_web"}`)
	this.Require().Equal(http.StatusOK, status, response)

	status, body := this.post("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {returns: [PetA, PetB]}
schemas:
  PetA: {type: object, properties: {id: {type: string}}}
  PetB: {type: object, properties: {id: {type: integer}}}
`}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"resource.type_conflict","path":"consumes;petstore_api;graphql;query;pet;returns","source":"web.yaml","details":{"resource":"consumes petstore_api query pet","property":"$.id","type":"integer","declaredIn":"web.yaml","declaredType":"string"},"text":[{"plain":"conflicting type for property "},{"code":"\"$.id\""},{"plain":" of consumes petstore_api query pet: integer here, string in web.yaml"}]}`+
		`]}`, body)
	this.Equal(0, this.countRows("contracts"))
}

func (this *IntegrationSuite) TestPublishContract_EachGraphQLListEntry_FollowsThePerSchemaRules() {
	status, response := this.post("/api/participants", `{"participant":"petstore_web"}`)
	this.Require().Equal(http.StatusOK, status, response)

	status, body := this.post("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"web.yaml", `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: [~, PetArgs, MaybePetArgs], returns: [Pet, Owner]}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePetArgs: {ref: PetArgs, nullable: true}
  Pet: {type: object, properties: {id: {type: string}}}
`}))

	this.Equal(http.StatusBadRequest, status)

	var refused struct {
		Violations []struct {
			Code string `json:"code"`
			Path string `json:"path"`
		} `json:"violations"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &refused), body)

	var described []string
	for _, found := range refused.Violations {
		described = append(described, found.Code+" "+found.Path)
	}

	this.ElementsMatch([]string{
		"schema.arguments_not_object consumes;petstore_api;graphql;query;pet;arguments",
		"schema.unresolved_name consumes;petstore_api;graphql;query;pet;returns",
	}, described, body)
}
