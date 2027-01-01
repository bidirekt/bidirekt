package integration_test

import (
	"context"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const sameAsCLIPaymentsContract = `contract: bidirekt
provides:
  rest:
    /charges:
      post:
        responses:
          201: Charge
    /charges/*:
      get:
        responses:
          200: Charge
          404: ~
schemas:
  Charge:
    type: object
    properties:
      amount: {type: string}
`

const sameAsCLIGraph = `contract: bidirekt
provides:
  graphql:
    graph: shop_graph
`

const sameAsCLICatalogSDL = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key"])

type Query {
  product(id: ID!): Product
}

type Product @key(fields: "id") {
  id: ID!
  age: Int!
}
`

const sameAsCLICheckoutContract = `contract: bidirekt
consumes:
  payments:
    rest:
      /charges:
        post:
          responses:
            201: Charge
      /charges/*:
        get:
          responses:
            200: Charge
            410: ~
  shipping:
    rest:
      /labels:
        get:
          responses:
            200: ~
  shop_graph:
    graphql:
      query:
        product: {arguments: ProductArgs, returns: MaybeProduct}
        offers: {returns: MaybeProduct}
schemas:
  Charge:
    type: object
    properties:
      amount: {type: number}
      currency: {type: string}
  ProductArgs: {type: object, properties: {id: {type: string}}}
  MaybeProduct: {ref: Product, nullable: true}
  Product:
    type: object
    properties:
      age: {type: string}
`

// What the CLI prints for this check, from the verdict on.
const sameAsCLIReport = `checkout 1.5 cannot be deployed to production

payments (3.1, deployed):
  GET /charges/*
    response 410:
      - checkout reads response 410, but payments answers only 200 or 404
        → checkout: read response 200 or 404
        → payments: answer 410
  Charge.amount — checkout reads it as number, but payments provides string (2 places)
    → checkout: read it as string
    → payments: provide it as number there
      · POST /charges response 201 at "$.amount" (payments: Charge.amount)
      · GET /charges/* response 200 at "$.amount" (payments: Charge.amount)
  Charge.currency — checkout reads it, but payments doesn't provide it (2 places)
    → checkout: stop reading it, or handle its absence in the code and mark it optional
    → payments: provide it
      · POST /charges response 201 at "$.currency"
      · GET /charges/* response 200 at "$.currency"

shipping:
  GET /labels
    response 200:
      - checkout calls GET /labels, but shipping is not deployed in production
        → shipping: deploy it to production first

shop_graph (catalog 4.0, deployed):
  query offers
    - checkout calls query offers, but shop_graph doesn't provide it
      → checkout: stop calling it
      → shop_graph: publish it
  Product.age — checkout reads it as String!, but shop_graph provides Int!
    → checkout: read it as Int!
    → shop_graph: provide it as String! there
      · query product returns at "$.age"
    deployed graph: /graphs/shop_graph
`

var (
	sameAsCLIOutsideTheReport = regexp.MustCompile(`(?s)<div class="cp-links">.*?</div>|<span class="(?:role|badge|fix-tag|res bad)">.*?</span>|<svg.*?</svg>`)
	sameAsCLIBlock            = regexp.MustCompile(`</?(?:p|div|li|ul|summary|details|h1)\b[^>]*>`)
	sameAsCLITag              = regexp.MustCompile(`<[^>]*>`)
	sameAsCLIPlaceCount       = regexp.MustCompile(` \(\d+ places\)$`)
)

func linesOfThePageForSameAsCLI(body string) []string {
	heading := body[strings.Index(body, `<h1>`) : strings.Index(body, `</h1>`)+len(`</h1>`)]
	report := body[strings.Index(body, `<div class="against">`):strings.Index(body, `</section>`)]
	text := sameAsCLIBlock.ReplaceAllString(sameAsCLIOutsideTheReport.ReplaceAllString(heading+report, ""), "\n")

	var lines []string
	for _, line := range strings.Split(html.UnescapeString(sameAsCLITag.ReplaceAllString(text, "")), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// The page draws with layout what the terminal draws with marks.
func linesOfTheCLIForSameAsCLI(report string) []string {
	var lines []string
	for _, line := range strings.Split(report, "\n") {
		line = strings.TrimSpace(line)
		for _, mark := range []string{"- ", "→ ", "· "} {
			line = strings.TrimPrefix(line, mark)
		}
		line = sameAsCLIPlaceCount.ReplaceAllString(strings.TrimSuffix(line, ":"), "")
		if line != "" {
			lines = append(lines, strings.Split(line, " — ")...)
		}
	}
	return lines
}

func (this *IntegrationSuite) mustPostForSameAsCLI(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) TestShowCheck_ReadsLikeTheReportOfTheCLI() {
	this.mustPostForSameAsCLI("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"payments", "catalog", "checkout"} {
		this.mustPostForSameAsCLI("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.mustPostForSameAsCLI("/api/contracts", this.publishBody("payments", "3.1", contractFragment{"payments.yaml", sameAsCLIPaymentsContract}))
	this.mustPostForSameAsCLI("/api/contracts", this.publishBody("catalog", "4.0", contractFragment{"graph.yaml", sameAsCLIGraph}, contractFragment{"catalog.graphqls", sameAsCLICatalogSDL}))
	this.mustPostForSameAsCLI("/api/contracts", this.publishBody("checkout", "1.5", contractFragment{"checkout.yaml", sameAsCLICheckoutContract}))
	this.mustPostForSameAsCLI("/api/deployments", `{"participant":"payments","version":"3.1","environment":"production"}`)
	this.mustPostForSameAsCLI("/api/deployments", `{"participant":"catalog","version":"4.0","environment":"production"}`)
	this.mustPostForSameAsCLI("/api/can-i-deploy", `{"participant":"checkout","version":"1.5","environment":"production"}`)

	var checkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))
	status, _, body := this.getPage("/checks/"+strconv.FormatInt(checkID, 10), this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status, body)

	this.Equal(linesOfTheCLIForSameAsCLI(sameAsCLIReport), linesOfThePageForSameAsCLI(body))
}
