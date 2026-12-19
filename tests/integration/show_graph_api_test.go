package integration_test

import (
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showGraphApiReaderEmail    = "show-graph-api-reader@x.com"
	showGraphApiReaderPassword = "show-graph-api-reader-correct-horse"
	showGraphApiGraphFile      = "contract: bidirekt\nprovides:\n  graphql:\n    graph: petstore_graph\n"
	showGraphApiLink           = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key"])
`
	showGraphApiPetsSDL = showGraphApiLink + `
type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
  name: String!
}
`
	showGraphApiReviewsSDL = showGraphApiLink + `
type Pet @key(fields: "id") {
  id: ID!
  rating: Int!
}
`
)

func (this *IntegrationSuite) showGraphApiPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) showGraphApiSeed() {
	this.showGraphApiPost("/api/environments", `{"environment":"staging"}`)
	this.showGraphApiPost("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_pets", "petstore_reviews"} {
		this.showGraphApiPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
	graph := contractFragment{"graph.yaml", showGraphApiGraphFile}
	this.showGraphApiPost("/api/contracts", this.publishBody("petstore_pets", "1.0.0", graph, contractFragment{"pets.graphqls", showGraphApiPetsSDL}))
	this.showGraphApiPost("/api/contracts", this.publishBody("petstore_reviews", "2.0.0", graph, contractFragment{"reviews.graphqls", showGraphApiReviewsSDL}))
	this.showGraphApiPost("/api/deployments", `{"participant":"petstore_pets","version":"1.0.0","environment":"production"}`)
	this.showGraphApiPost("/api/deployments", `{"participant":"petstore_reviews","version":"2.0.0","environment":"production"}`)
	this.showGraphApiPost("/api/deployments", `{"participant":"petstore_reviews","version":"2.0.0","environment":"staging"}`)
}

func (this *IntegrationSuite) TestShowGraphApi_AnswersEachEnvironmentWithItsDeployedSubgraphs() {
	this.showGraphApiSeed()
	this.createActiveUser(showGraphApiReaderEmail, model.PermissionRead, showGraphApiReaderPassword)

	status, _, body := this.getWithToken("/api/show-graph?name=petstore_graph", this.signInToApi(showGraphApiReaderEmail, showGraphApiReaderPassword))

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
  "message": "graph shown",
  "name": "petstore_graph",
  "environments": [
    {
      "environment": {"id": 1, "name": "staging"},
      "members": [{"participant": "petstore_reviews", "version": "2.0.0"}],
      "leftOut": [],
      "errors": []
    },
    {
      "environment": {"id": 2, "name": "production"},
      "members": [
        {"participant": "petstore_pets", "version": "1.0.0"},
        {"participant": "petstore_reviews", "version": "2.0.0"}
      ],
      "leftOut": [],
      "errors": []
    }
  ]
}`, body)
}

func (this *IntegrationSuite) TestShowGraphApi_InvalidNameIsBadRequest() {
	for query, message := range map[string]string{
		"":               "invalid name",
		"?name=Petstore": "invalid name",
	} {
		this.Run(query, func() {
			status, body := this.get("/api/show-graph" + query)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"`+message+`"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestShowGraphApi_UnknownGraphIsNotFound() {
	this.showGraphApiSeed()

	status, body := this.get("/api/show-graph?name=petstore_pets")

	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"graph not found"}`, body)
}

func (this *IntegrationSuite) TestShowGraphApi_NeedsAToken() {
	status, _, body := this.getWithToken("/api/show-graph?name=petstore_graph", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
