package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const reportTextPaymentsContract = `contract: bidirekt
provides:
  rest:
    /charges:
      post:
        responses:
          201: Charge
schemas:
  Charge: {type: object, properties: {amount: {type: string}}}
`

const reportTextAdminContract = `contract: bidirekt
consumes:
  payments:
    rest:
      /charges:
        post:
          responses:
            201: Charge
schemas:
  Charge: {type: object, properties: {amount: {type: string}}}
`

const reportTextCheckoutContract = `contract: bidirekt
provides:
  rest:
    /health:
      get:
        responses:
          200: ~
consumes:
  payments:
    rest:
      /charges:
        post:
          responses:
            201: Charge
            409: ~
      /refunds:
        get:
          responses:
            200: ~
  shop_graph:
    graphql:
      query:
        product: {returns: MaybeProduct}
schemas:
  Charge: {type: object, properties: {amount: {type: number}}}
  MaybeProduct: {ref: Product, nullable: true}
  Product: {type: object, properties: {f1: {type: string}}}
`

const reportTextCheckoutWithoutHealthContract = `contract: bidirekt
provides:
  rest:
    /ready:
      get:
        responses:
          200: ~
`

const reportTextMonitorContract = `contract: bidirekt
consumes:
  checkout:
    rest:
      /health:
        get:
          responses:
            200: ~
            503: ~
`

const reportTextGraphContract = `contract: bidirekt
provides:
  graphql:
    graph: shop_graph
`

// Every field both subgraphs resolve with another type is one cause.
func reportTextSubgraph(query, fieldType string) contractFragment {
	sdl := `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key", "@shareable"])

type Query {
  ` + query + `: Product
}

type Product @key(fields: "id") {
  id: ID!
`
	for field := range 7 {
		sdl += "  f" + strconv.Itoa(field+1) + ": " + fieldType + " @shareable\n"
	}

	return contractFragment{"schema.graphqls", sdl + "}\n"}
}

// reportText is what the clients print, read as they read it.
type reportText struct {
	Verdict  phraseJSON `json:"verdict"`
	Compared phraseJSON `json:"compared"`
	Results  map[string]struct {
		Header    phraseJSON `json:"header"`
		Resources []struct {
			Title        phraseJSON `json:"title"`
			Lines        []lineJSON `json:"lines"`
			Interactions []struct {
				Interaction string     `json:"interaction"`
				Lines       []lineJSON `json:"lines"`
			} `json:"interactions"`
		} `json:"resources"`
		Fields json.RawMessage `json:"fields"`
	} `json:"results"`
}

func (this *IntegrationSuite) postForReportText(path, body string) string {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)

	return response
}

func (this *IntegrationSuite) publishForReportText(participant, version string, deployed bool, fragments ...contractFragment) {
	this.postForReportText("/api/contracts", this.publishBody(participant, version, fragments...))
	if deployed {
		this.postForReportText("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
	}
}

func (this *IntegrationSuite) setupForReportText() {
	this.postForReportText("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"payments", "admin", "catalog", "reviews", "checkout", "monitor"} {
		this.postForReportText("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishForReportText("payments", "3.1", true, contractFragment{"payments.yaml", reportTextPaymentsContract})
	this.publishForReportText("catalog", "4.0", true, contractFragment{"graph.yaml", reportTextGraphContract}, reportTextSubgraph("product", "String"))
	this.publishForReportText("reviews", "1.1", true, contractFragment{"graph.yaml", reportTextGraphContract}, reportTextSubgraph("review", "Int"))
}

func (this *IntegrationSuite) checkForReportText(participant, version string) string {
	return this.postForReportText("/api/can-i-deploy", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
}

func (this *IntegrationSuite) readReportText(answer string) reportText {
	var read reportText
	this.Require().NoError(json.Unmarshal([]byte(answer), &read), answer)

	return read
}

func (this *IntegrationSuite) lastCheckIDForReportText() (id string) {
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id)::text FROM compatibility_checks`).Scan(&id))

	return id
}

func (this *IntegrationSuite) showCheckForReportText(id string) string {
	status, body := this.get("/api/show-check?id=" + id)
	this.Require().Equal(http.StatusOK, status, body)

	return body
}

func (this *IntegrationSuite) TestReportText_CanIDeployAndValidateSayTheSameOfTheirOwnSubject() {
	this.setupForReportText()
	this.publishForReportText("checkout", "1.5", false, contractFragment{"checkout.yaml", reportTextCheckoutContract})
	validateBody, err := json.Marshal(map[string]any{
		"participant": "checkout",
		"environment": "production",
		"contracts":   []contractFragment{{"checkout.yaml", reportTextCheckoutContract}},
	})
	this.Require().NoError(err)

	canIDeploy := this.checkForReportText("checkout", "1.5")
	validate := this.postForReportText("/api/contracts/validate", string(validateBody))

	deployText, validateText := this.readReportText(canIDeploy), this.readReportText(validate)
	this.Equal("checkout 1.5 cannot be deployed to production", deployText.Verdict.String())
	this.Equal("checkout local contract cannot be deployed to production", validateText.Verdict.String())
	this.Equal(phraseJSON{}, deployText.Compared)
	this.Equal(phraseJSON{}, validateText.Compared)
	this.Equal(deployText.Results, validateText.Results)

	payments := deployText.Results["payments"]
	this.Equal("payments (3.1, deployed)", payments.Header.String())
	this.Require().Len(payments.Resources, 2)
	this.Equal("checkout reads response 409, but payments answers only 201", payments.Resources[0].Interactions[0].Lines[0].Text.String())
	this.Equal("checkout calls GET /refunds, but payments doesn't provide it", payments.Resources[1].Interactions[0].Lines[0].Text.String())
	this.JSONEq(`[{
		"field": [{"code": "Charge.amount"}],
		"text": [{"name": "checkout"}, {"plain": " reads it as "}, {"code": "number"}, {"plain": ", but "}, {"name": "payments"}, {"plain": " provides "}, {"code": "string"}],
		"fixes": [
			{"participant": "checkout", "beingDeployed": true, "action": "read it as string"},
			{"participant": "payments", "beingDeployed": false, "action": "provide it as number there"}
		],
		"places": [{
			"at": [{"code": "POST /charges"}, {"plain": " response 201 at "}, {"code": "\"$.amount\""}, {"plain": " ("}, {"name": "payments"}, {"plain": ": "}, {"code": "Charge.amount"}, {"plain": ")"}],
			"breaks": [{"reason": "property_type_mismatch", "role": "consumer", "details": {
				"property": "$.amount", "consumerField": "Charge.amount", "providerField": "Charge.amount",
				"consumerName": "checkout", "providerName": "payments", "consumerPropertyType": "number", "providerPropertyType": "string"
			}}]
		}],
		"graph": null
	}]`, string(payments.Fields))
}

func (this *IntegrationSuite) TestReportText_AGraphWithSevenCausesShowsFiveAndKeepsTheSevenInTheDetails() {
	this.setupForReportText()
	this.publishForReportText("checkout", "1.5", false, contractFragment{"checkout.yaml", reportTextCheckoutContract})

	graph := this.readReportText(this.checkForReportText("checkout", "1.5")).Results["shop_graph"]

	this.Equal("shop_graph (catalog 4.0 + reviews 1.1, deployed)", graph.Header.String())
	this.Require().Len(graph.Resources, 1)
	this.Require().Len(graph.Resources[0].Lines, 1)
	line := graph.Resources[0].Lines[0]
	this.Equal("checkout calls query product, but shop_graph can't be built in production", line.Text.String())
	this.Equal([]fixJSON{{Participant: "shop_graph subgraphs", Action: "make it compose"}}, line.Fixes)
	this.Equal("shop_graph", *line.Graph)
	this.Require().Len(line.Causes, 6)
	this.Equal("catalog 4.0 resolves Product.f1 as String, but reviews 1.1 as Int", line.Causes[0].String())
	this.Equal("and 2 more", line.Causes[5].String())
	this.Require().Len(line.Breaks, 1)
	this.Len(strings.Split(line.Breaks[0].Details["causes"], "\n"), 7)
}

func (this *IntegrationSuite) TestReportText_AnAllowedDeploySaysWhatItWasComparedWith() {
	this.setupForReportText()
	this.publishForReportText("admin", "1.0", true, contractFragment{"admin.yaml", reportTextAdminContract})
	this.publishForReportText("monitor", "1.0", false, contractFragment{"monitor.yaml", reportTextAdminContract})

	this.JSONEq(`{
		"message": "contract checked successfully",
		"participant": "monitor", "version": "1.0", "environment": "production",
		"deployable": true,
		"verdict": [{"name": "monitor"}, {"plain": " 1.0 can be deployed to "}, {"name": "production"}],
		"compared": [{"plain": "compared with: "}, {"name": "payments"}],
		"results": {"payments": {
			"deployable": true, "participantVersion": "3.1",
			"header": [{"name": "payments"}, {"plain": " (3.1, deployed)"}],
			"resources": [], "fields": []
		}}
	}`, this.checkForReportText("monitor", "1.0"))

	this.publishForReportText("monitor", "2.0", false, contractFragment{"monitor.yaml", "contract: bidirekt\nschemas: {}\n"})
	this.JSONEq(`{
		"message": "contract checked successfully",
		"participant": "monitor", "version": "2.0", "environment": "production",
		"deployable": true,
		"verdict": [{"name": "monitor"}, {"plain": " 2.0 can be deployed to "}, {"name": "production"}],
		"compared": [{"plain": "nothing deployed in "}, {"name": "production"}, {"plain": " to compare with"}],
		"results": {}
	}`, this.checkForReportText("monitor", "2.0"))
}

func (this *IntegrationSuite) TestReportText_ShowCheckAnswersTheReportOfTheCanIDeployThatCreatedIt() {
	this.setupForReportText()
	this.publishForReportText("checkout", "1.5", true, contractFragment{"checkout.yaml", reportTextCheckoutContract})
	this.publishForReportText("monitor", "1.0", true, contractFragment{"monitor.yaml", reportTextMonitorContract})
	this.publishForReportText("checkout", "1.6", false, contractFragment{"checkout.yaml", reportTextCheckoutWithoutHealthContract})
	this.publishForReportText("admin", "1.0", false, contractFragment{"admin.yaml", reportTextAdminContract})
	this.publishForReportText("admin", "2.0", false, contractFragment{"admin.yaml", "contract: bidirekt\nschemas: {}\n"})
	this.publishForReportText("catalog", "5.0", false, contractFragment{"graph.yaml", reportTextGraphContract}, reportTextSubgraph("offer", "Float"))

	for _, checked := range []struct {
		participant, version string
		deployable           bool
	}{
		{"checkout", "1.5", false}, {"checkout", "1.6", false}, {"catalog", "5.0", true}, {"admin", "1.0", true}, {"admin", "2.0", true},
	} {
		this.Run(checked.participant+" "+checked.version, func() {
			answer := this.checkForReportText(checked.participant, checked.version)
			this.Equal(checked.deployable, this.readCheckAnswer(answer).Deployable)
			shown := this.showCheckForReportText(this.lastCheckIDForReportText())

			var created, read struct {
				Verdict  json.RawMessage `json:"verdict"`
				Compared json.RawMessage `json:"compared"`
				Results  json.RawMessage `json:"results"`
			}
			this.Require().NoError(json.Unmarshal([]byte(answer), &created))
			this.Require().NoError(json.Unmarshal([]byte(shown), &read))
			this.Equal(string(created.Verdict), string(read.Verdict))
			this.Equal(string(created.Compared), string(read.Compared))
			this.JSONEq(string(created.Results), string(read.Results))
		})
	}
}

// The stored trees say what broke: no break of theirs may be missing from the answer.
func (this *IntegrationSuite) TestReportText_EveryDistinctBreakOfTheStoredTreesIsInTheAnswer() {
	this.setupForReportText()
	this.publishForReportText("checkout", "1.5", true, contractFragment{"checkout.yaml", reportTextCheckoutContract})
	this.publishForReportText("monitor", "1.0", true, contractFragment{"monitor.yaml", reportTextMonitorContract})
	this.publishForReportText("checkout", "1.6", false, contractFragment{"checkout.yaml", reportTextCheckoutWithoutHealthContract})

	for version, expected := range map[string]int{"1.5": 4, "1.6": 1} {
		answer := this.checkForReportText("checkout", version)

		var stored string
		this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT report::text FROM compatibility_checks ORDER BY id DESC LIMIT 1`).Scan(&stored))
		for _, text := range []string{"verdict", "header", "cannot be deployed", "stop calling"} {
			this.NotContains(stored, text)
		}

		inTheTrees := this.distinctBreaksForReportText(stored)
		this.Len(inTheTrees, expected, version)
		this.Equal(inTheTrees, this.distinctBreaksForReportText(answer), version)
	}
}

func (this *IntegrationSuite) distinctBreaksForReportText(body string) []string {
	var read any
	this.Require().NoError(json.Unmarshal([]byte(body), &read))

	var breaks []string
	var collect func(value any)
	collect = func(value any) {
		switch value := value.(type) {
		case []any:
			for _, item := range value {
				collect(item)
			}
		case map[string]any:
			if _, isBreak := value["reason"]; isBreak {
				breaks = append(breaks, breaksJSON(value))
				return
			}
			for _, item := range value {
				collect(item)
			}
		}
	}
	collect(read)
	slices.Sort(breaks)

	return slices.Compact(breaks)
}

func (this *IntegrationSuite) TestReportText_ACheckStoredWithoutATreeOpensWithItsCounterparts() {
	this.setupForReportText()
	this.publishForReportText("checkout", "1.5", false, contractFragment{"checkout.yaml", reportTextCheckoutContract})
	this.publishForReportText("admin", "1.0", false, contractFragment{"admin.yaml", reportTextAdminContract})
	this.checkForReportText("checkout", "1.5")
	blockedID := this.lastCheckIDForReportText()
	this.checkForReportText("admin", "1.0")
	allowedID := this.lastCheckIDForReportText()
	_, err := this.Pool.Exec(context.Background(), `UPDATE compatibility_checks SET report = NULL`)
	this.Require().NoError(err)

	type notStoredCheck struct {
		Verdict phraseJSON `json:"verdict"`
		Report  struct {
			Stored       bool       `json:"stored"`
			NotStored    phraseJSON `json:"notStored"`
			Counterparts []struct {
				Name  string `json:"name"`
				Label string `json:"label"`
			} `json:"counterparts"`
		} `json:"report"`
		Results json.RawMessage `json:"results"`
	}
	var blocked, allowed notStoredCheck
	this.Require().NoError(json.Unmarshal([]byte(this.showCheckForReportText(blockedID)), &blocked))
	this.Require().NoError(json.Unmarshal([]byte(this.showCheckForReportText(allowedID)), &allowed))

	this.Equal("checkout 1.5 cannot be deployed to production", blocked.Verdict.String())
	this.False(blocked.Report.Stored)
	this.Equal(phraseJSON{{"plain": "Why it broke wasn't stored for this check. Run can-i-deploy again to see it."}}, blocked.Report.NotStored)
	this.Require().Len(blocked.Report.Counterparts, 2)
	this.Equal("Blocked", blocked.Report.Counterparts[0].Label)
	this.JSONEq(`{
		"payments": {"deployable": false, "participantVersion": "3.1", "header": [{"name": "payments"}, {"plain": " (3.1, deployed)"}], "resources": [], "fields": []},
		"shop_graph": {"deployable": false, "participantVersion": "catalog 4.0 + reviews 1.1", "header": [{"name": "shop_graph"}, {"plain": " (catalog 4.0 + reviews 1.1, deployed)"}], "resources": [], "fields": []}
	}`, string(blocked.Results))

	this.Equal("admin 1.0 can be deployed to production", allowed.Verdict.String())
	this.Equal(phraseJSON{}, allowed.Report.NotStored)
	this.Require().Len(allowed.Report.Counterparts, 1)
	this.Equal("Can deploy", allowed.Report.Counterparts[0].Label)
	this.JSONEq(`{
		"payments": {"deployable": true, "participantVersion": "3.1", "header": [{"name": "payments"}, {"plain": " (3.1, deployed)"}], "resources": [], "fields": []}
	}`, string(allowed.Results))
}
