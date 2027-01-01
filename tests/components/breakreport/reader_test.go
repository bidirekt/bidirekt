package breakreport_test

import (
	"encoding/json"
	"testing"

	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	graphqlbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/graphql"
	restbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
)

func newReader() *breakreport.Reader {
	return breakreport.NewReader([]breakreport.ProtocolSection{graphqlbreakreport.New(), restbreakreport.New()})
}

func toReport(contract string, deployable bool, tree string) breakreport.Report {
	return newReader().ToReport(breakreport.Check{
		Participant: "checkout",
		Contract:    contract,
		Environment: "production",
		Deployable:  deployable,
		Tree:        json.RawMessage(tree),
	})
}

func TestABlockedCheck_MarshalsToTheWholeReport(t *testing.T) {
	report := toReport("1.5", false, `{
		"catalog": {"deployable": false, "members": {"inventory": "4.0", "reviews": "1.1"}, "operations": {"query": {"product": {"returns": [
			{"reason": "provider_graph_not_composable", "role": "consumer", "details": {"graph": "catalog", "cause": "they disagree", "causes": "they disagree"}}
		]}}}},
		"payments": {"deployable": false, "participantVersion": "3.1", "endpoints": {"/charges": {"post": {"201": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.amount", "consumerPropertyType": "number", "providerPropertyType": "string"}}
		]}}}},
		"pet-store": {"deployable": false, "participantVersion": "2.0", "endpoints": {"/pets": {"get": {"200": [
			{"reason": "provider_resource_not_found", "role": "consumer"}
		]}}}},
		"shipping": {"deployable": true, "participantVersion": null}
	}`)

	raw, err := json.Marshal(report)

	require.NoError(t, err)
	assert.JSONEq(t, `{
		"verdict": [{"name": "checkout"}, {"plain": " 1.5 cannot be deployed to "}, {"name": "production"}],
		"compared": [],
		"results": {
			"pet-store": {
				"deployable": false,
				"participantVersion": "2.0",
				"header": [{"name": "pet-store"}, {"plain": " (2.0, deployed)"}],
				"resources": [{
					"resource": {"protocol": "rest", "method": "GET", "path": "/pets"},
					"title": [{"code": "GET /pets"}],
					"lines": [],
					"interactions": [{
						"interaction": "response 200",
						"lines": [{
							"text": [{"name": "checkout"}, {"plain": " calls "}, {"code": "GET /pets"}, {"plain": ", but "}, {"name": "pet-store"}, {"plain": " doesn't provide it"}],
							"causes": [],
							"fixes": [
								{"participant": "checkout", "beingDeployed": true, "action": "stop calling it"},
								{"participant": "pet-store", "beingDeployed": false, "action": "publish it"}
							],
							"graph": null,
							"breaks": [{"reason": "provider_resource_not_found", "role": "consumer"}]
						}]
					}]
				}],
				"fields": []
			},
			"payments": {
				"deployable": false,
				"participantVersion": "3.1",
				"header": [{"name": "payments"}, {"plain": " (3.1, deployed)"}],
				"resources": [],
				"fields": [{
					"field": [{"code": "\"$.amount\""}],
					"text": [{"name": "checkout"}, {"plain": " reads it as "}, {"code": "number"}, {"plain": ", but "}, {"name": "payments"}, {"plain": " provides "}, {"code": "string"}],
					"fixes": [
						{"participant": "checkout", "beingDeployed": true, "action": "read it as string"},
						{"participant": "payments", "beingDeployed": false, "action": "provide it as number"}
					],
					"places": [{
						"at": [{"code": "POST /charges"}, {"plain": " response 201 at "}, {"code": "\"$.amount\""}],
						"breaks": [{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.amount", "consumerPropertyType": "number", "providerPropertyType": "string"}}]
					}],
					"graph": null
				}]
			},
			"catalog": {
				"deployable": false,
				"members": {"inventory": "4.0", "reviews": "1.1"},
				"header": [{"name": "catalog"}, {"plain": " (inventory 4.0 + reviews 1.1, deployed)"}],
				"resources": [{
					"resource": {"protocol": "graphql", "operation": "query", "field": "product"},
					"title": [{"code": "query product"}],
					"lines": [{
						"text": [{"name": "checkout"}, {"plain": " calls "}, {"code": "query product"}, {"plain": ", but "}, {"name": "catalog"}, {"plain": " can't be built in "}, {"name": "production"}],
						"causes": [[{"plain": "they disagree"}]],
						"fixes": [{"participant": "catalog subgraphs", "beingDeployed": false, "action": "make it compose"}],
						"graph": "catalog",
						"breaks": [{"reason": "provider_graph_not_composable", "role": "consumer", "details": {"graph": "catalog", "cause": "they disagree", "causes": "they disagree"}}]
					}],
					"interactions": []
				}],
				"fields": []
			},
			"shipping": {"deployable": true, "participantVersion": null, "header": [{"name": "shipping"}], "resources": [], "fields": []}
		}
	}`, string(raw))
}

func TestAnAllowedCheck_SaysWhatItWasComparedWith(t *testing.T) {
	report := toReport("1.5", true, `{"b_api": {"deployable": true, "participantVersion": "2.0"}, "a_api": {"deployable": true, "participantVersion": "1.0"}}`)

	assert.Equal(t, breakreport.Phrase{breakreport.Name("checkout"), breakreport.Plain(" 1.5 can be deployed to "), breakreport.Name("production")}, report.Verdict)
	assert.Equal(t, breakreport.Phrase{breakreport.Plain("compared with: "), breakreport.Name("a_api"), breakreport.Plain(", "), breakreport.Name("b_api")}, report.Compared)
}

func TestAnAllowedCheckWithNoCounterpart_SaysNothingIsDeployed(t *testing.T) {
	report := toReport("1.5", true, `{}`)

	assert.Equal(t, breakreport.Phrase{breakreport.Plain("nothing deployed in "), breakreport.Name("production"), breakreport.Plain(" to compare with")}, report.Compared)
	assert.Empty(t, report.Results)
}

func TestTheVerdictOfALocalContract_NamesIt(t *testing.T) {
	report := toReport(breakreport.LocalContract, false, `{}`)

	assert.Equal(t, "checkout local contract cannot be deployed to production", report.Verdict.String())
}

func TestHeaders(t *testing.T) {
	cases := []struct {
		name        string
		counterpart string
		header      string
	}{
		{"deployed version", `{"deployable": false, "participantVersion": "2.0"}`, "shop (2.0, deployed)"},
		{"nothing deployed", `{"deployable": false, "participantVersion": null}`, "shop"},
		{"graph", `{"deployable": false, "members": {"reviews": "1.1", "inventory": "4.0"}}`, "shop (inventory 4.0 + reviews 1.1, deployed)"},
		{"graph with the subgraph under check", `{"deployable": false, "members": {"reviews": "1.1", "checkout": "1.5"}}`, "shop (checkout 1.5 candidate + reviews 1.1, deployed)"},
		{"graph with a local contract", `{"deployable": false, "members": {"reviews": "1.1", "checkout": ""}}`, "shop (checkout (local candidate) + reviews 1.1, deployed)"},
	}

	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			report := toReport("1.5", false, `{"shop": `+each.counterpart+`}`)

			assert.Equal(t, each.header, report.Results["shop"].Header.String())
		})
	}
}

func TestACounterpartBreakingInBothProtocols_HasTheResourcesOfBothThenTheFieldsOfBoth(t *testing.T) {
	result := toReport("1.5", false, `{"shop": {"deployable": false, "participantVersion": "2.0",
		"operations": {"query": {"pet": {"returns": [
			{"reason": "provider_resource_not_found", "role": "consumer"},
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.a"}}
		]}}},
		"endpoints": {"/pets": {"get": {"200": [
			{"reason": "provider_resource_not_found", "role": "consumer"},
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.z"}}
		]}}}
	}}`).Results["shop"]

	require.Len(t, result.Resources, 2)
	assert.Equal(t, "GET /pets", result.Resources[0].Title.String())
	assert.Equal(t, "query pet", result.Resources[1].Title.String())
	require.Len(t, result.Fields, 2)
	assert.Equal(t, `"$.z"`, result.Fields[0].Field.String())
	assert.Equal(t, `"$.a"`, result.Fields[1].Field.String())
	assert.Equal(t, 4, result.Breaks())
}

func TestTheSameBreakOfOneField_IsOneBlockWithItsPlaces(t *testing.T) {
	result := toReport("1.5", false, `{"shop": {"deployable": false, "participantVersion": "2.0", "endpoints": {
		"/pets": {"get": {"200": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$[].id", "consumerField": "Pet.id", "consumerPropertyType": "string", "providerPropertyType": "integer"}},
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$[].id", "consumerField": "Pet.id", "consumerPropertyType": "string", "providerPropertyType": "float"}}
		]}},
		"/pets/*": {"get": {"200": [
			{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.id", "consumerField": "Pet.id", "providerField": "Record.id", "consumerPropertyType": "string", "providerPropertyType": "integer"}}
		]}}
	}}}`).Results["shop"]

	require.Len(t, result.Fields, 2)
	assert.Equal(t, "checkout reads it as string, but shop provides float", result.Fields[0].Text.String())
	assert.Len(t, result.Fields[0].Places, 1)
	assert.Equal(t, "provide it as string", result.Fields[0].Fixes[1].Action)

	merged := result.Fields[1]
	require.Len(t, merged.Places, 2)
	assert.Equal(t, `GET /pets response 200 at "$[].id"`, merged.Places[0].At.String())
	assert.Equal(t, `GET /pets/* response 200 at "$.id" (shop: Record.id)`, merged.Places[1].At.String())
	assert.Equal(t, "provide it as string there", merged.Fixes[1].Action)
	assert.Equal(t, 2, result.Breaks())
}

func TestAPlaceRepeatedInABlock_ShowsOnceAndKeepsEachDistinctBreak(t *testing.T) {
	result := toReport("1.5", false, `{"shop": {"deployable": false, "participantVersion": "2.0", "endpoints": {"/orders": {"get": {"200": [
		{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.pay", "consumerField": "Order.pay", "providerField": "Pix.pay"}},
		{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.pay", "consumerField": "Order.pay", "providerField": "Card.pay"}},
		{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.pay", "consumerField": "Order.pay", "providerField": "Card.pay"}}
	]}}}}}`).Results["shop"]

	require.Len(t, result.Fields, 1)
	require.Len(t, result.Fields[0].Places, 1)
	place := result.Fields[0].Places[0]
	assert.Equal(t, `GET /orders response 200 at "$.pay" (shop: Card.pay)`, place.At.String())
	require.Len(t, place.Breaks, 2)
	assert.Equal(t, "Card.pay", place.Breaks[0].Details["providerField"])
	assert.Equal(t, "Pix.pay", place.Breaks[1].Details["providerField"])
	assert.Equal(t, "provide it there", result.Fields[0].Fixes[1].Action)
}

func TestACheckWithoutATree_HasItsCounterpartsWithoutBreaks(t *testing.T) {
	report := newReader().ToReport(breakreport.Check{
		Participant: "checkout",
		Contract:    "1.5",
		Environment: "production",
		Counterparts: []breakreport.ComparedCounterpart{
			{Name: "payments", Version: null.StringFrom("3.1")},
			{Name: "shipping", Deployable: true},
		},
	})

	raw, err := json.Marshal(report.Results)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"payments": {"deployable": false, "participantVersion": "3.1", "header": [{"name": "payments"}, {"plain": " (3.1, deployed)"}], "resources": [], "fields": []},
		"shipping": {"deployable": true, "participantVersion": null, "header": [{"name": "shipping"}], "resources": [], "fields": []}
	}`, string(raw))
	assert.Equal(t, "checkout 1.5 cannot be deployed to production", report.Verdict.String())
}

type bareSection struct{}

func (this bareSection) Protocol() model.Protocol {
	return "bare"
}

func (this bareSection) ReportKey() string {
	return "bare"
}

func (this bareSection) ToSection(breakreport.CheckedCounterpart, json.RawMessage) (breakreport.Section, error) {
	return breakreport.Section{Resources: []breakreport.Resource{{Interactions: []breakreport.Interaction{{Lines: []breakreport.Line{{}}}}}}}, nil
}

func TestListsAProtocolLeavesOut_AreNeverNull(t *testing.T) {
	report := breakreport.NewReader([]breakreport.ProtocolSection{bareSection{}}).ToReport(breakreport.Check{Tree: json.RawMessage(`{"shop": {"bare": {}}}`)})

	raw, err := json.Marshal(report.Results["shop"].Resources)

	require.NoError(t, err)
	assert.JSONEq(t, `[{"resource": null, "title": [], "lines": [], "interactions": [{"interaction": "", "lines": [
		{"text": [], "causes": [], "fixes": [], "graph": null, "breaks": []}
	]}]}]`, string(raw))
}

func TestAnUndecodableTree_Panics(t *testing.T) {
	assert.Panics(t, func() { toReport("1.5", false, `[`) })
	assert.Panics(t, func() { toReport("1.5", false, `{"shop": {"endpoints": "not a tree"}}`) })
	assert.Panics(t, func() { toReport("1.5", false, `{"shop": {"operations": "not a tree"}}`) })
}
