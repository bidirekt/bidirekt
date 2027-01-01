package graphql_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	graphqlbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/model"
)

func toResult(t *testing.T, operations string) breakreport.CounterpartResult {
	t.Helper()

	report := breakreport.NewReader([]breakreport.ProtocolSection{graphqlbreakreport.New()}).ToReport(breakreport.Check{
		Participant: "web",
		Contract:    "1.0.0",
		Environment: "production",
		Tree:        json.RawMessage(`{"api": {"deployable": false, "participantVersion": "4.0.0", "operations": ` + operations + `}}`),
	})
	require.Contains(t, report.Results, "api")

	return report.Results["api"]
}

func toGraphResult(t *testing.T, operations string) breakreport.CounterpartResult {
	t.Helper()

	report := breakreport.NewReader([]breakreport.ProtocolSection{graphqlbreakreport.New()}).ToReport(breakreport.Check{
		Participant: "web",
		Contract:    "1.0.0",
		Environment: "production",
		Tree:        json.RawMessage(`{"shop": {"deployable": false, "members": {"api": "4.0.0", "reviews": "1.1.0"}, "operations": ` + operations + `}}`),
	})
	require.Contains(t, report.Results, "shop")

	return report.Results["shop"]
}

func fixTexts(fixes []breakreport.Fix) []string {
	texts := make([]string, 0, len(fixes))
	for _, fix := range fixes {
		texts = append(texts, fix.Participant+": "+fix.Action)
	}

	return texts
}

func placeTexts(places []breakreport.Place) []string {
	texts := make([]string, 0, len(places))
	for _, place := range places {
		texts = append(texts, place.At.String())
	}

	return texts
}

func TestPlugin_IsTheGraphQLOperationsSection(t *testing.T) {
	section := graphqlbreakreport.New()

	assert.Equal(t, model.Protocol("graphql"), section.Protocol())
	assert.Equal(t, "operations", section.ReportKey())
}

func TestEachBreakOfAnOperation_ReadsLikeTheCLI(t *testing.T) {
	cases := []struct {
		name   string
		broken string
		text   string
		causes []string
		fixes  []string
		graph  string
	}{
		{"not found", `{"reason": "provider_resource_not_found", "role": "consumer"}`,
			"web calls query pet, but api doesn't provide it", nil, []string{"web: stop calling it", "api: publish it"}, ""},
		{"provider not deployed", `{"reason": "provider_resource_not_deployed_in_environment", "role": "consumer"}`,
			"web calls query pet, but api is not deployed in production", nil, []string{"api: deploy it to production first"}, ""},
		{"graph not deployed", `{"reason": "provider_resource_not_deployed_in_environment", "role": "consumer", "details": {"graph": "shop"}}`,
			"web calls query pet, but api is not deployed in production", nil, []string{"api: deploy a subgraph of it to production first"}, ""},
		{"removed", `{"reason": "provider_resource_removed_but_still_consumed", "role": "provider"}`,
			"web removed query pet, but api still calls it", nil, []string{"web: keep it until api stops calling it", "api: stop calling it"}, ""},
		{"removed through a graph", `{"reason": "provider_resource_removed_but_still_consumed", "role": "provider", "details": {"graph": "shop"}}`,
			"web (via shop) removed query pet, but api still calls it", nil, []string{"web: keep it until api stops calling it", "api: stop calling it"}, ""},
		{"graph does not compose, consumer", `{"reason": "provider_graph_not_composable", "role": "consumer", "details": {"graph": "shop", "cause": "cause 1", "causes": "cause 1\ncause 2"}}`,
			"web calls query pet, but shop can't be built in production", []string{"cause 1", "cause 2"}, []string{"shop subgraphs: make it compose"}, "shop"},
		{"graph does not compose, subgraph", `{"reason": "provider_graph_not_composable", "role": "provider", "details": {"graph": "shop", "cause": "cause 1", "causes": "cause 1"}}`,
			"web (via shop) makes shop fail to compose in production, and api calls query pet", []string{"cause 1"}, []string{"web: make shop compose"}, "shop"},
		{"graph does not compose, only the first cause stored", `{"reason": "provider_graph_not_composable", "role": "consumer", "details": {"graph": "shop", "cause": "cause 1"}}`,
			"web calls query pet, but shop can't be built in production", []string{"cause 1"}, []string{"shop subgraphs: make it compose"}, "shop"},
		{"missing role", `{"reason": "property_missing_in_provider", "details": {"property": "$.name"}}`,
			"property_missing_in_provider (property: $.name)", nil, []string{}, ""},
		{"unknown role", `{"reason": "provider_resource_not_found", "role": "owner"}`,
			"provider_resource_not_found", nil, []string{}, ""},
		{"reason of the other side", `{"reason": "provider_resource_removed_but_still_consumed", "role": "consumer"}`,
			"provider_resource_removed_but_still_consumed", nil, []string{}, ""},
		{"unknown reason", `{"reason": "something_new", "role": "consumer", "details": {"size": "2", "color": "red"}}`,
			"something_new (color: red, size: 2)", nil, []string{}, ""},
		{"field break without its path", `{"reason": "property_missing_in_provider", "role": "consumer", "details": {"propertyType": "string"}}`,
			"property_missing_in_provider (propertyType: string)", nil, []string{}, ""},
	}

	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			result := toResult(t, `{"query": {"pet": {"returns": [`+each.broken+`]}}}`)

			assert.Empty(t, result.Fields)
			require.Len(t, result.Resources, 1)
			resource := result.Resources[0]
			assert.Equal(t, map[string]string{"protocol": "graphql", "operation": "query", "field": "pet"}, resource.Resource)
			assert.Equal(t, breakreport.Phrase{breakreport.Code("query pet")}, resource.Title)
			assert.Empty(t, resource.Interactions)
			require.Len(t, resource.Lines, 1)
			line := resource.Lines[0]
			assert.Equal(t, each.text, line.Text.String())
			assert.Equal(t, each.fixes, fixTexts(line.Fixes))
			assert.Equal(t, each.graph, line.Graph.String)
			var causes []string
			for _, cause := range line.Causes {
				causes = append(causes, cause.String())
			}
			assert.Equal(t, each.causes, causes)

			var reported model.ReportBreak
			require.NoError(t, json.Unmarshal([]byte(each.broken), &reported))
			assert.Equal(t, []model.ReportBreak{reported}, line.Breaks)
		})
	}
}

func TestEachBreakOfAField_ReadsLikeTheCLI(t *testing.T) {
	const returns, arguments = "returns", "arguments"
	cases := []struct {
		name        string
		interaction string
		broken      string
		text        string
		fixes       []string
	}{
		{"missing in provider, consumer", returns, `"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.name"}`,
			"web reads it, but api doesn't provide it", []string{"web: stop reading it", "api: provide it"}},
		{"missing in provider, provider", returns, `"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.name"}`,
			"web doesn't provide it, but api reads it", []string{"web: provide it", "api: stop reading it"}},
		{"optional in provider, consumer", returns, `"reason": "property_optional_in_provider_required_in_consumer", "role": "consumer", "details": {"property": "$.name"}`,
			"web requires it, but api only sometimes provides it", []string{"web: handle its absence in the code, then mark it optional", "api: always provide it"}},
		{"optional in provider, provider", returns, `"reason": "property_optional_in_provider_required_in_consumer", "role": "provider", "details": {"property": "$.name"}`,
			"web provides it only sometimes, but api requires it", []string{"web: always provide it", "api: handle its absence in the code, then mark it optional"}},
		{"type mismatch in the returns, consumer", returns, `"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web reads it as string, but api provides integer", []string{"web: read it as integer", "api: provide it as string"}},
		{"type mismatch in the returns, provider", returns, `"reason": "property_type_mismatch", "role": "provider", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web provides it as integer, but api reads string", []string{"web: provide it as string", "api: read it as integer"}},
		{"nullable in provider, consumer", returns, `"reason": "property_nullable_in_provider_not_nullable_in_consumer", "role": "consumer", "details": {"property": "$.name"}`,
			"web doesn't accept null, but api may provide null", []string{"web: handle null in the code, then mark it nullable", "api: stop providing null"}},
		{"nullable in provider, provider", returns, `"reason": "property_nullable_in_provider_not_nullable_in_consumer", "role": "provider", "details": {"property": "$.name"}`,
			"web may provide null, but api doesn't accept it", []string{"web: stop providing null", "api: handle null in the code, then mark it nullable"}},
		{"member missing in the returns, consumer", returns, `"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.name", "member": "sold"}`,
			`web reads "sold", but api doesn't provide it`, []string{`web: stop reading "sold"`, `api: provide "sold"`}},
		{"member missing in the returns, provider", returns, `"reason": "property_member_missing_in_provider", "role": "provider", "details": {"property": "$.name", "member": "sold"}`,
			`web doesn't provide "sold", but api reads it`, []string{`web: provide "sold"`, `api: stop reading "sold"`}},
		{"missing in consumer, consumer", arguments, `"reason": "property_missing_in_consumer", "role": "consumer", "details": {"property": "$.name"}`,
			"web doesn't send it, but api requires it", []string{"web: send it", "api: stop requiring it, then mark it optional"}},
		{"missing in consumer, provider", arguments, `"reason": "property_missing_in_consumer", "role": "provider", "details": {"property": "$.name"}`,
			"web requires it, but api doesn't send it", []string{"web: stop requiring it, then mark it optional", "api: send it"}},
		{"optional in consumer, consumer", arguments, `"reason": "property_optional_in_consumer_required_in_provider", "role": "consumer", "details": {"property": "$.name"}`,
			"web sends it only sometimes, but api requires it", []string{"web: always send it", "api: handle its absence in the code, then mark it optional"}},
		{"optional in consumer, provider", arguments, `"reason": "property_optional_in_consumer_required_in_provider", "role": "provider", "details": {"property": "$.name"}`,
			"web requires it, but api sends it only sometimes", []string{"web: handle its absence in the code, then mark it optional", "api: always send it"}},
		{"type mismatch in the arguments, consumer", arguments, `"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web sends it as string, but api expects integer", []string{"web: send integer", "api: accept string"}},
		{"type mismatch in the arguments, provider", arguments, `"reason": "property_type_mismatch", "role": "provider", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web expects it as integer, but api sends string", []string{"web: accept string", "api: send integer"}},
		{"nullable in consumer, consumer", arguments, `"reason": "property_nullable_in_consumer_not_nullable_in_provider", "role": "consumer", "details": {"property": "$.name"}`,
			"web may send null, but api doesn't accept it", []string{"web: stop sending null", "api: handle null in the code, then mark it nullable"}},
		{"nullable in consumer, provider", arguments, `"reason": "property_nullable_in_consumer_not_nullable_in_provider", "role": "provider", "details": {"property": "$.name"}`,
			"web doesn't accept null, but api may send it", []string{"web: handle null in the code, then mark it nullable", "api: stop sending null"}},
		{"member missing in the arguments, consumer", arguments, `"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.name", "member": "sold"}`,
			`web sends "sold", but api doesn't accept it`, []string{`web: stop sending "sold"`, `api: accept "sold"`}},
		{"member missing in the arguments, provider", arguments, `"reason": "property_member_missing_in_provider", "role": "provider", "details": {"property": "$.name", "member": "sold"}`,
			`web doesn't accept "sold", but api sends it`, []string{`web: accept "sold"`, `api: stop sending "sold"`}},
		{"missing in provider arguments, consumer", arguments, `"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.name"}`,
			"web sends it, but api doesn't accept it", []string{"web: stop sending it", "api: accept it"}},
		{"missing in provider arguments, provider", arguments, `"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.name"}`,
			"web doesn't accept it, but api sends it", []string{"web: accept it", "api: stop sending it"}},
	}

	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			result := toResult(t, `{"query": {"pet": {"`+each.interaction+`": [{`+each.broken+`}]}}}`)

			assert.Empty(t, result.Resources)
			require.Len(t, result.Fields, 1)
			assert.Equal(t, each.text, result.Fields[0].Text.String())
			assert.Equal(t, each.fixes, fixTexts(result.Fields[0].Fixes))
			assert.Equal(t, `"$.name"`, result.Fields[0].Field.String())
			assert.False(t, result.Fields[0].Graph.Valid)
		})
	}
}

func TestAGraphWithSevenCauses_ShowsFiveAndKeepsThemAllInTheDetails(t *testing.T) {
	const causes = "cause 1\ncause 2\ncause 3\ncause 4\ncause 5\ncause 6\ncause 7"
	tree, err := json.Marshal(map[string]any{"query": map[string]any{"pet": map[string]any{"returns": []model.ReportBreak{
		{Reason: "provider_graph_not_composable", Role: model.RoleConsumer, Details: map[string]string{"graph": "shop", "cause": "cause 1", "causes": causes}},
	}}}})
	require.NoError(t, err)

	line := toGraphResult(t, string(tree)).Resources[0].Lines[0]

	shown := make([]string, 0, len(line.Causes))
	for _, cause := range line.Causes {
		shown = append(shown, cause.String())
	}
	assert.Equal(t, []string{"cause 1", "cause 2", "cause 3", "cause 4", "cause 5", "and 2 more"}, shown)
	assert.Equal(t, causes, line.Breaks[0].Details["causes"])
}

func TestAGraphWithFiveCauses_ShowsThemAll(t *testing.T) {
	line := toGraphResult(t, `{"query": {"pet": {"returns": [{"reason": "provider_graph_not_composable", "role": "consumer", "details": {"graph": "shop", "cause": "1", "causes": "1\n2\n3\n4\n5"}}]}}}`).Resources[0].Lines[0]

	require.Len(t, line.Causes, 5)
	assert.Equal(t, "5", line.Causes[4].String())
}

func TestABreakOfTheConsumerOfASubgraph_SaysViaTheGraphAndLinksIt(t *testing.T) {
	result := toResult(t, `{"query": {"pet": {"returns": [
		{"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.name", "graph": "shop"}}
	]}}}`)

	field := result.Fields[0]
	assert.Equal(t, "web (via shop) doesn't provide it, but api reads it", field.Text.String())
	assert.Equal(t, []string{"web: provide it", "api: stop reading it"}, fixTexts(field.Fixes))
	assert.Equal(t, "shop", field.Graph.String)
}

func TestTheSameBreakDirectlyAndThroughTheGraph_StaysInSeparateBlocks(t *testing.T) {
	result := toResult(t, `{"query": {"pet": {"returns": [
		{"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.name", "graph": "shop"}},
		{"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.name"}}
	]}}}`)

	require.Len(t, result.Fields, 2)
	assert.False(t, result.Fields[0].Graph.Valid)
	assert.True(t, result.Fields[1].Graph.Valid)
}

func TestAFieldOfAGraph_LinksTheGraphItself(t *testing.T) {
	result := toGraphResult(t, `{"query": {"pet": {"returns": [
		{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.name"}},
		{"reason": "provider_resource_not_found", "role": "consumer"}
	]}}}`)

	assert.Equal(t, "web reads it, but shop doesn't provide it", result.Fields[0].Text.String())
	assert.Equal(t, "shop", result.Fields[0].Graph.String)
	assert.False(t, result.Resources[0].Lines[0].Graph.Valid)
}

func TestAPlace_NamesTheInteractionThePathTheArgumentAndTheOtherField(t *testing.T) {
	cases := []struct {
		name        string
		interaction string
		details     string
		field       string
		at          string
	}{
		{"argument of the operation", "arguments", `{"property": "$", "argument": "owner", "consumerField": "Query.pet(owner:)"}`,
			"Query.pet(owner:)", `query pet arguments (argument "owner")`},
		{"argument of a nested field", "returns", `{"property": "$.reviews", "argument": "first", "consumerField": "ReviewsArgs.first"}`,
			"ReviewsArgs.first", `query pet returns at "$.reviews" (argument "first")`},
		{"both sides name the field the same", "returns", `{"property": "$", "consumerField": "Query.pet", "providerField": "Query.pet"}`,
			"Query.pet", `query pet returns at "$"`},
		{"each side names the field its way", "returns", `{"property": "$.age", "consumerField": "PetView.age", "providerField": "Pet.age"}`,
			"PetView.age", `query pet returns at "$.age" (api: Pet.age)`},
		{"no side names the field", "returns", `{"property": "$"}`,
			`"$"`, `query pet returns at "$"`},
		{"names with quotes", "returns", `{"property": "$[\"owner.name\"]", "argument": "[\"user.name\"]"}`,
			`"$["owner.name"]"`, `query pet returns at "$["owner.name"]" (argument "["user.name"]")`},
	}

	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			result := toResult(t, `{"query": {"pet": {"`+each.interaction+`": [{"reason": "property_missing_in_provider", "role": "consumer", "details": `+each.details+`}]}}}`)

			require.Len(t, result.Fields, 1)
			assert.Equal(t, each.field, result.Fields[0].Field.String())
			assert.Equal(t, []string{each.at}, placeTexts(result.Fields[0].Places))
		})
	}
}

func TestANestedArgument_IsSomethingTheConsumerSends(t *testing.T) {
	result := toResult(t, `{"query": {"pet": {"returns": [
		{"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.reviews", "argument": "first", "consumerField": "ReviewsArgs.first"}}
	]}}}`)

	assert.Equal(t, "web doesn't accept it, but api sends it", result.Fields[0].Text.String())
	assert.Equal(t, []string{"web: accept it", "api: stop sending it there"}, fixTexts(result.Fields[0].Fixes))
}

func TestOperationsAndPlacesFollowTheOperationAndTheField(t *testing.T) {
	const broken = `{"returns": [
		{"reason": "provider_resource_not_found", "role": "consumer"},
		{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.id", "consumerField": "Pet.id"}}
	]}`
	result := toResult(t, `{"query": {"pets": `+broken+`, "pet": `+broken+`}, "mutation": {"adopt": `+broken+`}}`)

	var titles []string
	for _, resource := range result.Resources {
		titles = append(titles, resource.Title.String())
	}
	assert.Equal(t, []string{"mutation adopt", "query pet", "query pets"}, titles)
	require.Len(t, result.Fields, 1)
	assert.Equal(t, []string{`mutation adopt returns at "$.id"`, `query pet returns at "$.id"`, `query pets returns at "$.id"`}, placeTexts(result.Fields[0].Places))
}
