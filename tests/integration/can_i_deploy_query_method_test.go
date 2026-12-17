package integration_test

import (
	"context"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

const queryMethodProviderContract = `contract: bidirekt
provides:
  rest:
    /pets/search:
      query:
        request: PetSearch
        responses:
          200: PetPage
schemas:
  PetSearch:
    type: object
    properties:
      name: { type: string }
  PetPage:
    type: object
    properties:
      total: { type: integer }
`

const queryMethodConsumerContract = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets/search:
        query:
          request: PetSearch
          responses:
            200: PetPage
schemas:
  PetSearch:
    type: object
    properties:
      name: { type: string }
  PetPage:
    type: object
    properties:
      total: { type: integer }
      next: { type: string }
`

func (this *IntegrationSuite) mustPostForQueryMethod(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) queryMethodResources() []string {
	rows, err := this.Pool.Query(context.Background(),
		`SELECT concat_ws(' ', r.direction, r.consumed_provider, r.body_role, rr.method, rr.endpoint, rr.response_status_code)
		   FROM resources r
		   JOIN rest_resources rr ON rr.resource_id = r.id
		  ORDER BY r.direction, r.body_role`)
	this.Require().NoError(err)

	resources, err := pgx.CollectRows(rows, pgx.RowTo[string])
	this.Require().NoError(err)

	return resources
}

func (this *IntegrationSuite) TestQueryMethod_PublishesOnBothSidesAndCanIDeployReportsItsBreaksUnderQuery() {
	this.mustPostForQueryMethod("/api/environments", `{"environment":"production"}`)
	this.mustPostForQueryMethod("/api/participants", `{"participant":"pets_api"}`)
	this.mustPostForQueryMethod("/api/participants", `{"participant":"pets_web"}`)
	this.mustPostForQueryMethod("/api/contracts", this.publishBody("pets_api", "1.0.0", contractFragment{"api.yaml", queryMethodProviderContract}))
	this.mustPostForQueryMethod("/api/contracts", this.publishBody("pets_web", "1.0.0", contractFragment{"web.yaml", queryMethodConsumerContract}))

	this.Equal([]string{
		"consumes pets_api input query /pets/search",
		"consumes pets_api output query /pets/search 200",
		"provides input query /pets/search",
		"provides output query /pets/search 200",
	}, this.queryMethodResources())

	this.mustPostForQueryMethod("/api/deployments", `{"participant":"pets_api","version":"1.0.0","environment":"production"}`)

	status, body := this.post("/api/can-i-deploy", `{"participant":"pets_web","version":"1.0.0","environment":"production"}`)
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
		"message": "contract checked successfully",
		"participant": "pets_web",
		"version": "1.0.0",
		"environment": "production",
		"deployable": false,
		"results": {
			"pets_api": {
				"deployable": false,
				"participantVersion": "1.0.0",
				"endpoints": {
					"/pets/search": {
						"query": {
							"200": [{
								"reason": "property_missing_in_provider",
								"role": "consumer",
								"details": {"property": "$.next", "consumerField": "PetPage.next", "consumerName": "pets_web", "providerName": "pets_api", "propertyType": "string"}
							}]
						}
					}
				}
			}
		}
	}`, body)

	var checkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	status, _, page := this.getPage("/checks/"+strconv.FormatInt(checkID, 10), this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status, page)
	this.Contains(page, `<span class="meth">QUERY</span><span>/pets/search</span>`)
}
