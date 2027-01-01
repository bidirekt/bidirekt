package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
)

const (
	graphqlCheckReportStylesheet = `<link rel="stylesheet" href="/assets/break_report.css">`
)

const graphqlCheckAPISDL = `type Query {
  pet(id: ID!): Pet
}

type Pet {
  id: ID!
  age: Int!
  reviews(first: Int!, filter: ReviewFilter): [String!]!
}

input ReviewFilter {
  minStars: Int
}
`

const graphqlCheckOrdersSDL = `type Query {
  orders: [String!]!
}
`

const graphqlCheckWebV1SDL = `type Query {
  stats: Int!
}
`

const graphqlCheckWebV2SDL = `type Query {
  version: String!
}
`

const graphqlCheckAdminContract = `contract: bidirekt
consumes:
  petstore_web:
    graphql:
      query:
        stats: {returns: Stats}
schemas:
  Stats: {type: integer}
`

const graphqlCheckWebV2Contract = `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
        owner: {returns: Owner}
  petstore_orders:
    graphql:
      query:
        orders: {returns: OrderList}
schemas:
  PetArgs: {type: object, properties: {owner: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet:
    type: object
    properties:
      age: {type: string}
      reviews: {type: array, items: {type: string}, arguments: ReviewsArgs}
  ReviewsArgs: {type: object, properties: {filter: {ref: ReviewFilter}}}
  ReviewFilter: {type: object, properties: {maxStars: {type: integer}}}
  Owner: {type: object, properties: {id: {type: string}}}
  OrderList: {type: array, items: {type: string}}
`

func (this *IntegrationSuite) mustPostForGraphQLCheck(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) publishForGraphQLCheck(participant, version string, contracts ...contractFragment) {
	this.mustPostForGraphQLCheck("/api/contracts", this.publishBody(participant, version, contracts...))
}

func (this *IntegrationSuite) deployForGraphQLCheck(participant, version string) {
	this.mustPostForGraphQLCheck("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
}

func (this *IntegrationSuite) checkPathForGraphQLCheck(participant, version string) string {
	this.mustPostForGraphQLCheck("/api/can-i-deploy", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)

	var checkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	return "/checks/" + strconv.FormatInt(checkID, 10)
}

func (this *IntegrationSuite) graphqlOnlyCheckPage() string {
	this.mustPostForGraphQLCheck("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_orders", "petstore_web", "petstore_admin"} {
		this.mustPostForGraphQLCheck("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishForGraphQLCheck("petstore_api", "1.4.0", contractFragment{"schema.graphqls", graphqlCheckAPISDL})
	this.deployForGraphQLCheck("petstore_api", "1.4.0")
	this.publishForGraphQLCheck("petstore_orders", "1.0.0", contractFragment{"schema.graphqls", graphqlCheckOrdersSDL})
	this.publishForGraphQLCheck("petstore_web", "2.0.0", contractFragment{"schema.graphqls", graphqlCheckWebV1SDL})
	this.deployForGraphQLCheck("petstore_web", "2.0.0")
	this.publishForGraphQLCheck("petstore_admin", "1.0.0", contractFragment{"admin.yaml", graphqlCheckAdminContract})
	this.deployForGraphQLCheck("petstore_admin", "1.0.0")
	this.publishForGraphQLCheck("petstore_web", "3.0.0",
		contractFragment{"web.yaml", graphqlCheckWebV2Contract},
		contractFragment{"schema.graphqls", graphqlCheckWebV2SDL},
	)

	status, _, body := this.getPage(this.checkPathForGraphQLCheck("petstore_web", "3.0.0"), this.signInAsAdmin())
	this.Require().Equal(http.StatusOK, status, body)

	return body
}

func (this *IntegrationSuite) TestShowCheck_DrawsTheBreaksOfCounterpartsThatBreakOnlyInGraphQL() {
	body := this.graphqlOnlyCheckPage()

	this.Equal(3, strings.Count(body, `<details class="cp" open>`))
	this.NotContains(body, `class="cp-row"`)
	this.Equal(1, strings.Count(body, graphqlCheckReportStylesheet))
	this.Less(strings.Index(body, `<body `), strings.Index(body, graphqlCheckReportStylesheet))
	this.Less(strings.Index(body, graphqlCheckReportStylesheet), strings.Index(body, `<nav class="crumbs"`))

	this.Contains(body, `<p class="brk-title"><code>query owner</code></p>`)
	this.Contains(body, `<b class="name">petstore_web</b> calls <code>query owner</code>, but <b class="name">petstore_api</b> doesn&#39;t provide it`)
	this.Contains(body, `<div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: stop calling it</p></div><div class="fix"><p><b>petstore_api</b>: publish it</p></div>`)

	this.Contains(body, `<b class="name">petstore_web</b> calls <code>query orders</code>, but <b class="name">petstore_orders</b> is not deployed in <b class="name">production</b>`)
	this.Contains(body, `<div class="fix"><p><b>petstore_orders</b>: deploy it to production first</p></div>`)

	this.Contains(body, `<b class="name">petstore_web</b> removed <code>query stats</code>, but <b class="name">petstore_admin</b> still calls it`)
	this.Contains(body, `<div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: keep it until petstore_admin stops calling it</p></div><div class="fix"><p><b>petstore_admin</b>: stop calling it</p></div>`)

	this.Contains(body, `<code>Query.pet(owner:)</code></p>`)
	this.Contains(body, `<li><code>query pet</code> arguments (argument <code>&#34;owner&#34;</code>)</li>`)
	this.Contains(body, `<code>Pet.age</code></p>`)
	this.Contains(body, `<b class="name">petstore_web</b> reads it as <code>String!</code>, but <b class="name">petstore_api</b> provides <code>Int!</code>`)
	this.Contains(body, `<div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: read it as Int!</p></div><div class="fix"><p><b>petstore_api</b>: provide it as String! there</p></div>`)
	this.Contains(body, `<li><code>query pet</code> returns at <code>&#34;$.age&#34;</code></li>`)

}

func (this *IntegrationSuite) TestShowCheck_ANestedArgumentBreakUnderReturnsReadsAsSentArguments() {
	body := this.graphqlOnlyCheckPage()

	this.Contains(body, `<code>ReviewFilter.maxStars</code></p>`)
	this.Contains(body, `<b class="name">petstore_web</b> sends it, but <b class="name">petstore_api</b> doesn&#39;t accept it`)
	this.Contains(body, `<div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: stop sending it</p></div><div class="fix"><p><b>petstore_api</b>: accept it</p></div>`)
	this.Contains(body, `<li><code>query pet</code> returns at <code>&#34;$.reviews&#34;</code> (argument <code>&#34;filter.maxStars&#34;</code>)</li>`)

	this.Contains(body, `<b class="name">petstore_web</b> doesn&#39;t send it, but <b class="name">petstore_api</b> requires it`)
	this.Contains(body, `<div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: send it</p></div><div class="fix"><p><b>petstore_api</b>: stop requiring it, then mark it optional there</p></div>`)
	this.Contains(body, `<li><code>query pet</code> returns at <code>&#34;$.reviews&#34;</code> (argument <code>&#34;first&#34;</code>)`)

	this.NotContains(body, `reads it, but <b class="name">petstore_api</b> doesn&#39;t provide it`)
}

func (this *IntegrationSuite) TestShowCheck_AnArgumentBreakShowsTheArgumentCoordinate() {
	body := this.graphqlOnlyCheckPage()

	this.Contains(body, `<code>Query.pet(id:)</code></p>`)
	this.Contains(body, `<li><code>query pet</code> arguments (argument <code>&#34;id&#34;</code>)</li>`)
	this.Contains(body, `<code>Pet.reviews(first:)</code></p>`)
	this.NotContains(body, `:arguments`)
}

func (this *IntegrationSuite) TestShowCheck_AFieldTheGraphQLProviderLacksIsFixedWithoutMarkingItOptional() {
	this.mustPostForGraphQLCheck("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web"} {
		this.mustPostForGraphQLCheck("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishForGraphQLCheck("petstore_api", "1.4.0", contractFragment{"schema.graphqls", graphqlCheckAPISDL})
	this.deployForGraphQLCheck("petstore_api", "1.4.0")
	this.publishForGraphQLCheck("petstore_web", "2.0.0", contractFragment{"web.yaml", `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {arguments: PetArgs, returns: MaybePet}
schemas:
  PetArgs: {type: object, properties: {id: {type: string}}}
  MaybePet: {ref: Pet, nullable: true}
  Pet:
    type: object
    properties:
      id: {type: string}
      bornAt: {type: string, optional: true}
`})

	status, _, body := this.getPage(this.checkPathForGraphQLCheck("petstore_web", "2.0.0"), this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<code>Pet.bornAt</code></p>`)
	this.Contains(body, `<b class="name">petstore_web</b> reads it, but <b class="name">petstore_api</b> doesn&#39;t provide it`)
	this.Contains(body, `<div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: stop reading it</p></div><div class="fix"><p><b>petstore_api</b>: provide it</p></div>`)
	this.NotContains(body, `mark it optional`)
}

func (this *IntegrationSuite) TestShowCheck_AGraphQLEnumReadWithoutASchemaNameIsWrittenWithItsValues() {
	this.mustPostForGraphQLCheck("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_web"} {
		this.mustPostForGraphQLCheck("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishForGraphQLCheck("petstore_api", "1.4.0", contractFragment{"schema.graphqls", `type Query {
  pet: Pet
}

type Pet {
  status: String!
}
`})
	this.deployForGraphQLCheck("petstore_api", "1.4.0")
	this.publishForGraphQLCheck("petstore_web", "2.0.0", contractFragment{"web.yaml", `contract: bidirekt
consumes:
  petstore_api:
    graphql:
      query:
        pet: {returns: MaybePet}
schemas:
  MaybePet: {ref: Pet, nullable: true}
  Pet:
    type: object
    properties:
      status: {type: enum, members: [SOLD, AVAILABLE]}
`})

	status, _, body := this.getPage(this.checkPathForGraphQLCheck("petstore_web", "2.0.0"), this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<code>Pet.status</code></p>`)
	this.Contains(body, `<b class="name">petstore_web</b> reads it as <code>enum (AVAILABLE | SOLD)!</code>, but <b class="name">petstore_api</b> provides <code>String!</code>`)
	this.Contains(body, `<div class="fix self"><span class="fix-tag">being deployed</span><p><b>petstore_web</b>: read it as String!</p></div><div class="fix"><p><b>petstore_api</b>: provide it as enum (AVAILABLE | SOLD)! there</p></div>`)
}
