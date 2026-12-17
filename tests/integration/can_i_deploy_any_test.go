package integration_test

import (
	"encoding/json"
	"net/http"
)

type anyTypeLeaf struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details"`
}

type anyTypeResponse struct {
	Deployable bool `json:"deployable"`
	Results    map[string]struct {
		Endpoints map[string]map[string]map[string][]anyTypeLeaf `json:"endpoints"`
	} `json:"results"`
}

const anyTypeProvider = `contract: bidirekt
provides:
  rest:
    /events:
      post:
        request: NewEvent
        responses:
          200: Event
schemas:
  NewEvent:
    type: object
    properties:
      payload: { type: any }
  Event:
    type: object
    properties:
      payload: { type: any }
      owner: { ref: Owner }
      metadata:
        type: map
        values: { type: object, properties: { label: { type: string } } }
  Owner:
    type: object
    properties:
      name: { type: string }
`

const anyTypeConsumerReadingAny = `contract: bidirekt
consumes:
  events_api:
    rest:
      /events:
        post:
          request: NewEvent
          responses:
            200: Event
schemas:
  NewEvent:
    type: object
    properties:
      payload:
        type: object
        properties:
          kind: { type: string }
  Event:
    type: object
    properties:
      owner: { type: any }
      metadata:
        type: map
        values: { type: any }
`

const anyTypeConsumerReadingAString = `contract: bidirekt
consumes:
  events_api:
    rest:
      /events:
        post:
          responses:
            200: Event
schemas:
  Event:
    type: object
    properties:
      payload: { type: string }
`

const anyTypeProviderOfANullableAndAnOptionalAny = `contract: bidirekt
provides:
  rest:
    /events:
      get:
        responses:
          200: Event
schemas:
  Event:
    type: object
    properties:
      payload: { type: any, nullable: true }
      trace: { type: any, optional: true }
`

const anyTypeConsumerReadingANonNullableAny = `contract: bidirekt
consumes:
  events_api:
    rest:
      /events:
        get:
          responses:
            200: Event
schemas:
  Event:
    type: object
    properties:
      payload: { type: any }
`

const anyTypeConsumerReadingARequiredAny = `contract: bidirekt
consumes:
  events_api:
    rest:
      /events:
        get:
          responses:
            200: Event
schemas:
  Event:
    type: object
    properties:
      trace: { type: any }
`

const anyTypeProviderOfAnAnyRoot = `contract: bidirekt
provides:
  rest:
    /events:
      get:
        responses:
          200: Payload
schemas:
  Payload: { type: any }
`

const anyTypeConsumerReadingTheRootAsAnObject = `contract: bidirekt
consumes:
  events_api:
    rest:
      /events:
        get:
          responses:
            200: Payload
schemas:
  Payload:
    type: object
    properties:
      kind: { type: string }
`

const anyTypeConsumerReadingTheRootAsAny = `contract: bidirekt
consumes:
  events_api:
    rest:
      /events:
        get:
          responses:
            200: Payload
schemas:
  Payload: { type: any }
`

func (this *IntegrationSuite) mustPostForAnyType(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) canIDeployForAnyType(provider, consumer string) anyTypeResponse {
	this.mustPostForAnyType("/api/environments", `{"environment":"production"}`)
	this.mustPostForAnyType("/api/participants", `{"participant":"events_api"}`)
	this.mustPostForAnyType("/api/participants", `{"participant":"events_web"}`)
	this.mustPostForAnyType("/api/contracts", this.publishBody("events_api", "1.0.0", contractFragment{"api.yaml", provider}))
	this.mustPostForAnyType("/api/deployments", `{"participant":"events_api","version":"1.0.0","environment":"production"}`)
	this.mustPostForAnyType("/api/contracts", this.publishBody("events_web", "1.0.0", contractFragment{"web.yaml", consumer}))

	status, body := this.post("/api/can-i-deploy", `{"participant":"events_web","version":"1.0.0","environment":"production"}`)
	this.Require().Equalf(http.StatusOK, status, "can-i-deploy: %s", body)

	var parsed anyTypeResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &parsed))

	return parsed
}

func (this *IntegrationSuite) TestCanIDeploy_AReaderOfAny_AcceptsWhatItIsGiven() {
	got := this.canIDeployForAnyType(anyTypeProvider, anyTypeConsumerReadingAny)

	this.True(got.Deployable)
	this.Empty(got.Results["events_api"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_AConsumerReadingAStringOfAProviderOfAny_IsATypeMismatch() {
	got := this.canIDeployForAnyType(anyTypeProvider, anyTypeConsumerReadingAString)

	this.False(got.Deployable)
	this.Equal(map[string]map[string]map[string][]anyTypeLeaf{
		"/events": {"post": {"200": {
			{Reason: "property_type_mismatch", Role: "consumer", Details: map[string]string{
				"property":             "$.payload",
				"consumerField":        "Event.payload",
				"providerField":        "Event.payload",
				"consumerName":         "events_web",
				"providerName":         "events_api",
				"consumerPropertyType": "string",
				"providerPropertyType": "any",
			}},
		}}},
	}, got.Results["events_api"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_AConsumerReadingANonNullableAnyOfANullableAny_BreaksOnNullability() {
	got := this.canIDeployForAnyType(anyTypeProviderOfANullableAndAnOptionalAny, anyTypeConsumerReadingANonNullableAny)

	this.False(got.Deployable)
	this.Equal(map[string]map[string]map[string][]anyTypeLeaf{
		"/events": {"get": {"200": {
			{Reason: "property_nullable_in_provider_not_nullable_in_consumer", Role: "consumer", Details: map[string]string{
				"property":      "$.payload",
				"consumerField": "Event.payload",
				"providerField": "Event.payload",
				"consumerName":  "events_web",
				"providerName":  "events_api",
				"propertyType":  "any",
			}},
		}}},
	}, got.Results["events_api"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_AConsumerRequiringAnOptionalAny_BreaksOnOptionality() {
	got := this.canIDeployForAnyType(anyTypeProviderOfANullableAndAnOptionalAny, anyTypeConsumerReadingARequiredAny)

	this.False(got.Deployable)
	this.Equal(map[string]map[string]map[string][]anyTypeLeaf{
		"/events": {"get": {"200": {
			{Reason: "property_optional_in_provider_required_in_consumer", Role: "consumer", Details: map[string]string{
				"property":      "$.trace",
				"consumerField": "Event.trace",
				"providerField": "Event.trace",
				"consumerName":  "events_web",
				"providerName":  "events_api",
				"propertyType":  "any",
			}},
		}}},
	}, got.Results["events_api"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_AConsumerReadingAnAnyRootAsAnObject_IsATypeMismatchAtTheRoot() {
	got := this.canIDeployForAnyType(anyTypeProviderOfAnAnyRoot, anyTypeConsumerReadingTheRootAsAnObject)

	this.False(got.Deployable)
	this.Equal(map[string]map[string]map[string][]anyTypeLeaf{
		"/events": {"get": {"200": {
			{Reason: "property_type_mismatch", Role: "consumer", Details: map[string]string{
				"property":             "$",
				"consumerField":        "Payload",
				"providerField":        "Payload",
				"consumerName":         "events_web",
				"providerName":         "events_api",
				"consumerPropertyType": "object",
				"providerPropertyType": "any",
			}},
		}}},
	}, got.Results["events_api"].Endpoints)
}

func (this *IntegrationSuite) TestCanIDeploy_AConsumerReadingAnAnyRootAsAny_IsDeployable() {
	got := this.canIDeployForAnyType(anyTypeProviderOfAnAnyRoot, anyTypeConsumerReadingTheRootAsAny)

	this.True(got.Deployable)
	this.Empty(got.Results["events_api"].Endpoints)
}
