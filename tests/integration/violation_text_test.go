package integration_test

import (
	"encoding/json"
	"net/http"
)

const violationTextYAML = `contract: bidirekt
provides:
  rest:
    /pets/{petId}:
      get:
        responses:
          200: Pet
  graphql:
    graph: Petstore-Graph
schemas:
  Pet:
    type: object
    properties:
      tags:
        type: array
      status:
        type: enum
        members: []
`

func (this *IntegrationSuite) TestViolationText_PublishAndValidateAnswerTheSameForTheSameFile() {
	for _, request := range []struct{ path, body string }{
		{"/api/environments", `{"environment":"production"}`},
		{"/api/participants", `{"participant":"pets_api"}`},
	} {
		status, body := this.post(request.path, request.body)
		this.Require().Equal(http.StatusOK, status, body)
	}

	validate := func(fields map[string]any) (int, string) {
		fields["contracts"] = []contractFragment{{"api.yaml", violationTextYAML}}
		request, err := json.Marshal(fields)
		this.Require().NoError(err)

		return this.post("/api/contracts/validate", string(request))
	}

	status, published := this.post("/api/contracts", this.publishBody("pets_api", "1", contractFragment{"api.yaml", violationTextYAML}))
	this.Require().Equal(http.StatusBadRequest, status, published)

	var sentences []string
	var refused struct {
		Violations []struct {
			Text []map[string]string `json:"text"`
		} `json:"violations"`
	}
	this.Require().NoError(json.Unmarshal([]byte(published), &refused))
	for _, violation := range refused.Violations {
		sentence := ""
		for _, segment := range violation.Text {
			this.Len(segment, 1)
			sentence += segment["plain"] + segment["code"]
		}
		sentences = append(sentences, sentence)
	}
	this.ElementsMatch([]string{
		`invalid endpoint "/pets/{petId}" in provides, write "/pets/*" (dynamic path segments must use *)`,
		`invalid graph name "Petstore-Graph" at provides graphql, must be lowercase letters and digits, words joined by _ or -`,
		`"members" is empty at schemas Pet properties status: list at least one value`,
		`array schema without items at schemas Pet properties tags`,
	}, sentences)

	status, body := validate(map[string]any{"participant": "pets_api", "environment": "production"})
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(published, body)

	status, body = validate(map[string]any{})
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(published, body)
}
