package integration_test

import (
	"encoding/json"
	"net/http"
)

type primitiveMembersLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type primitiveMembersResponse struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]primitiveMembersLeaf `json:"endpoints"`
	} `json:"results"`
}

const primitiveMembersProvider = `contract: bidirekt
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
        type: union
        members:
          string: { type: string }
          integer: { type: integer }
          boolean: { type: boolean }
`

const primitiveMembersProviderWithAnIntegerString = `contract: bidirekt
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
        type: union
        members:
          string: { ref: Code }
          integer: { type: integer }
  Code: { type: integer }
`

const primitiveMembersConsumer = `contract: bidirekt
consumes:
  pets_api:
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
        type: union
        members:
          string: { type: string }
          integer: { type: integer }
`

func (this *IntegrationSuite) mustPostForPrimitiveMembers(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) canIDeployForPrimitiveMembers(participant, version string) primitiveMembersResponse {
	status, body := this.post("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy %s %s: %s", participant, version, body)

	var parsed primitiveMembersResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &parsed))

	return parsed
}

func (this *IntegrationSuite) deployPrimitiveMembersProvider(provider string) {
	this.mustPostForPrimitiveMembers("/api/environments", `{"environment":"production"}`)
	this.mustPostForPrimitiveMembers("/api/participants", `{"participant":"pets_api"}`)
	this.mustPostForPrimitiveMembers("/api/participants", `{"participant":"pets_web"}`)
	this.mustPostForPrimitiveMembers("/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"api.yaml", provider}))
	this.mustPostForPrimitiveMembers("/api/deployments", `{"participant":"pets_api","version":"1.0.0","environment":"production"}`)
	this.mustPostForPrimitiveMembers("/api/contracts", this.publishBody("pets_web", "1.0.0", contractFragment{"web.yaml", primitiveMembersConsumer}))
}

func (this *IntegrationSuite) TestCanIDeploy_AUnionOfInlinePrimitives_ReadsAProviderWithAnExtraMember() {
	this.deployPrimitiveMembersProvider(primitiveMembersProvider)

	got := this.canIDeployForPrimitiveMembers("pets_web", "1.0.0")

	this.True(got.Deployable)
	this.Empty(got.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_ABreakInsideAPrimitiveMember_IsAtTheMemberPath() {
	this.deployPrimitiveMembersProvider(primitiveMembersProviderWithAnIntegerString)

	got := this.canIDeployForPrimitiveMembers("pets_web", "1.0.0")

	this.False(got.Deployable)
	this.Equal(map[string]map[string]map[string][]primitiveMembersLeaf{
		"/pets": {"get": {"200": {
			{Reason: "property_type_mismatch", Role: "consumer", Details: map[string]string{
				"property":             "$.id(string)",
				"consumerField":        "Pet.id(string)",
				"providerField":        "Pet.id(string)",
				"consumerName":         "pets_web",
				"providerName":         "pets_api",
				"consumerPropertyType": "string",
				"providerPropertyType": "integer",
			}},
		}}},
	}, got.Results["pets_api"].Endpoints)
}

func (this *IntegrationSuite) TestPublishContract_AnInlineMemberNotNamedAfterItsType_IsRefused() {
	this.mustPostForPrimitiveMembers("/api/participants", `{"participant":"pets_api"}`)

	status, body := this.post("/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"api.yaml", `contract: bidirekt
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
        type: union
        members:
          id: { type: integer }
          card: { type: object }
`}))

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"contract validation failed","violations":[`+
		`{"code":"member.inline_not_primitive","path":"schemas;Pet;properties;id;members;card","source":"api.yaml","details":{"member":"card","type":"object"},"text":[{"plain":"member "},{"code":"\"card\""},{"plain":" is written inline as object at schemas Pet properties id: only string, integer, float, number or boolean can be, use ref"}]},`+
		`{"code":"member.key_not_type","path":"schemas;Pet;properties;id;members;id","source":"api.yaml","details":{"member":"id","type":"integer"},"text":[{"plain":"inline member "},{"code":"\"id\""},{"plain":" must be named after its type, "},{"code":"\"integer\""},{"plain":" at schemas Pet properties id"}]}`+
		`]}`, body)
}
