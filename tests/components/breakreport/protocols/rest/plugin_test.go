package rest_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	restbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
)

func toResult(t *testing.T, endpoints string) breakreport.CounterpartResult {
	t.Helper()

	report := breakreport.NewReader([]breakreport.ProtocolSection{restbreakreport.New()}).ToReport(breakreport.Check{
		Participant: "web",
		Contract:    "1.0.0",
		Environment: "production",
		Tree:        json.RawMessage(`{"api": {"deployable": false, "participantVersion": "4.0.0", "endpoints": ` + endpoints + `}}`),
	})
	require.Contains(t, report.Results, "api")

	return report.Results["api"]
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

func TestPlugin_IsTheRestEndpointsSection(t *testing.T) {
	section := restbreakreport.New()

	assert.Equal(t, model.Protocol("rest"), section.Protocol())
	assert.Equal(t, "endpoints", section.ReportKey())
}

func TestEachBreakOfAnInteraction_ReadsLikeTheCLI(t *testing.T) {
	cases := []struct {
		name        string
		interaction string
		broken      string
		text        string
		fixes       []string
	}{
		{"endpoint not found", "200", `{"reason": "provider_resource_not_found", "role": "consumer"}`,
			"web calls GET /pets, but api doesn't provide it", []string{"web: stop calling it", "api: publish it"}},
		{"request body not found", "request", `{"reason": "provider_resource_interaction_not_found", "role": "consumer"}`,
			"web sends a request body, but api declares none", []string{"web: stop sending it", "api: accept a request body"}},
		{"response not found and no other declared", "200", `{"reason": "provider_resource_interaction_not_found", "role": "consumer"}`,
			"web reads response 200, but api declares no response", []string{"web: stop reading it", "api: answer 200"}},
		{"response not found among one", "200", `{"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "204"}}`,
			"web reads response 200, but api answers only 204", []string{"web: read response 204", "api: answer 200"}},
		{"response not found among many", "200", `{"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "201, 204, 404"}}`,
			"web reads response 200, but api answers only 201, 204 or 404", []string{"web: read response 201, 204 or 404", "api: answer 200"}},
		{"provider not deployed", "200", `{"reason": "provider_resource_not_deployed_in_environment", "role": "consumer"}`,
			"web calls GET /pets, but api is not deployed in production", []string{"api: deploy it to production first"}},
		{"request body removed", "request", `{"reason": "provider_resource_interaction_removed_but_still_consumed", "role": "provider"}`,
			"web dropped the request body of GET /pets, but api still sends it", []string{"web: keep accepting it until api stops sending it", "api: stop sending it"}},
		{"response removed and none left", "200", `{"reason": "provider_resource_interaction_removed_but_still_consumed", "role": "provider"}`,
			"web no longer answers GET /pets, but api still reads response 200", []string{"web: keep answering 200 until api stops reading it", "api: stop reading it"}},
		{"response removed and others left", "200", `{"reason": "provider_resource_interaction_removed_but_still_consumed", "role": "provider", "details": {"providerStatuses": "201, 204"}}`,
			"web now answers GET /pets only with 201 or 204, but api still reads response 200", []string{"web: keep answering 200 until api stops reading it", "api: read response 201 or 204"}},
		{"unknown reason", "200", `{"reason": "something_new", "role": "consumer", "details": {"size": "2", "color": "red"}}`,
			"something_new (color: red, size: 2)", []string{}},
		{"unknown reason without details", "200", `{"reason": "something_new", "role": "consumer"}`,
			"something_new", []string{}},
		{"field break without its path", "200", `{"reason": "property_missing_in_provider", "role": "consumer", "details": {"propertyType": "string"}}`,
			"property_missing_in_provider (propertyType: string)", []string{}},
		{"missing role", "200", `{"reason": "property_missing_in_provider", "details": {"property": "$.name"}}`,
			"property_missing_in_provider (property: $.name)", []string{}},
		{"unknown role", "200", `{"reason": "provider_resource_not_found", "role": "owner"}`,
			"provider_resource_not_found", []string{}},
		{"request body not found though responses are declared", "request", `{"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "200"}}`,
			"web sends a request body, but api declares none", []string{"web: stop sending it", "api: accept a request body"}},
		{"reason of the other side", "200", `{"reason": "provider_resource_not_found", "role": "provider"}`,
			"provider_resource_not_found", []string{}},
	}

	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			result := toResult(t, `{"/pets": {"get": {"`+each.interaction+`": [`+each.broken+`]}}}`)

			assert.Empty(t, result.Fields)
			require.Len(t, result.Resources, 1)
			assert.Empty(t, result.Resources[0].Lines)
			require.Len(t, result.Resources[0].Interactions, 1)
			require.Len(t, result.Resources[0].Interactions[0].Lines, 1)
			line := result.Resources[0].Interactions[0].Lines[0]
			assert.Equal(t, each.text, line.Text.String())
			assert.Equal(t, each.fixes, fixTexts(line.Fixes))
			assert.Empty(t, line.Causes)
			assert.False(t, line.Graph.Valid)

			var reported model.ReportBreak
			require.NoError(t, json.Unmarshal([]byte(each.broken), &reported))
			assert.Equal(t, []model.ReportBreak{reported}, line.Breaks)
		})
	}
}

func TestEachBreakOfAField_ReadsLikeTheCLI(t *testing.T) {
	const response, request = "200", "request"
	cases := []struct {
		name        string
		interaction string
		broken      string
		text        string
		fixes       []string
	}{
		{"missing in provider, consumer", response, `"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.name"}`,
			"web reads it, but api doesn't provide it", []string{"web: stop reading it, or handle its absence in the code and mark it optional", "api: provide it"}},
		{"missing in provider, provider", response, `"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.name"}`,
			"web doesn't provide it, but api reads it", []string{"web: provide it", "api: stop reading it, or handle its absence in the code and mark it optional"}},
		{"optional in provider, consumer", response, `"reason": "property_optional_in_provider_required_in_consumer", "role": "consumer", "details": {"property": "$.name"}`,
			"web requires it, but api only sometimes provides it", []string{"web: handle its absence in the code, then mark it optional", "api: always provide it"}},
		{"optional in provider, provider", response, `"reason": "property_optional_in_provider_required_in_consumer", "role": "provider", "details": {"property": "$.name"}`,
			"web provides it only sometimes, but api requires it", []string{"web: always provide it", "api: handle its absence in the code, then mark it optional"}},
		{"type mismatch in a response, consumer", response, `"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web reads it as string, but api provides integer", []string{"web: read it as integer", "api: provide it as string"}},
		{"type mismatch in a response, provider", response, `"reason": "property_type_mismatch", "role": "provider", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web provides it as integer, but api reads string", []string{"web: provide it as string", "api: read it as integer"}},
		{"nullable in provider, consumer", response, `"reason": "property_nullable_in_provider_not_nullable_in_consumer", "role": "consumer", "details": {"property": "$.name"}`,
			"web doesn't accept null, but api may provide null", []string{"web: handle null in the code, then mark it nullable", "api: stop providing null"}},
		{"nullable in provider, provider", response, `"reason": "property_nullable_in_provider_not_nullable_in_consumer", "role": "provider", "details": {"property": "$.name"}`,
			"web may provide null, but api doesn't accept it", []string{"web: stop providing null", "api: handle null in the code, then mark it nullable"}},
		{"member missing in a response, consumer", response, `"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.name", "member": "sold"}`,
			`web reads "sold", but api doesn't provide it`, []string{`web: stop reading "sold"`, `api: provide "sold"`}},
		{"member missing in a response, provider", response, `"reason": "property_member_missing_in_provider", "role": "provider", "details": {"property": "$.name", "member": "sold"}`,
			`web doesn't provide "sold", but api reads it`, []string{`web: provide "sold"`, `api: stop reading "sold"`}},
		{"missing in consumer, consumer", request, `"reason": "property_missing_in_consumer", "role": "consumer", "details": {"property": "$.name"}`,
			"web doesn't send it, but api requires it", []string{"web: send it", "api: stop requiring it, then mark it optional"}},
		{"missing in consumer, provider", request, `"reason": "property_missing_in_consumer", "role": "provider", "details": {"property": "$.name"}`,
			"web requires it, but api doesn't send it", []string{"web: stop requiring it, then mark it optional", "api: send it"}},
		{"optional in consumer, consumer", request, `"reason": "property_optional_in_consumer_required_in_provider", "role": "consumer", "details": {"property": "$.name"}`,
			"web sends it only sometimes, but api requires it", []string{"web: always send it", "api: handle its absence in the code, then mark it optional"}},
		{"optional in consumer, provider", request, `"reason": "property_optional_in_consumer_required_in_provider", "role": "provider", "details": {"property": "$.name"}`,
			"web requires it, but api sends it only sometimes", []string{"web: handle its absence in the code, then mark it optional", "api: always send it"}},
		{"type mismatch in a request, consumer", request, `"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web sends it as string, but api expects integer", []string{"web: send integer", "api: accept string"}},
		{"type mismatch in a request, provider", request, `"reason": "property_type_mismatch", "role": "provider", "details": {"property": "$.name", "consumerPropertyType": "string", "providerPropertyType": "integer"}`,
			"web expects it as integer, but api sends string", []string{"web: accept string", "api: send integer"}},
		{"nullable in consumer, consumer", request, `"reason": "property_nullable_in_consumer_not_nullable_in_provider", "role": "consumer", "details": {"property": "$.name"}`,
			"web may send null, but api doesn't accept it", []string{"web: stop sending null", "api: handle null in the code, then mark it nullable"}},
		{"nullable in consumer, provider", request, `"reason": "property_nullable_in_consumer_not_nullable_in_provider", "role": "provider", "details": {"property": "$.name"}`,
			"web doesn't accept null, but api may send it", []string{"web: handle null in the code, then mark it nullable", "api: stop sending null"}},
		{"member missing in a request, consumer", request, `"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.name", "member": "sold"}`,
			`web sends "sold", but api doesn't accept it`, []string{`web: stop sending "sold"`, `api: accept "sold"`}},
		{"member missing in a request, provider", request, `"reason": "property_member_missing_in_provider", "role": "provider", "details": {"property": "$.name", "member": "sold"}`,
			`web doesn't accept "sold", but api sends it`, []string{`web: accept "sold"`, `api: stop sending "sold"`}},
	}

	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			result := toResult(t, `{"/pets": {"post": {"`+each.interaction+`": [{`+each.broken+`}]}}}`)

			assert.Empty(t, result.Resources)
			require.Len(t, result.Fields, 1)
			assert.Equal(t, each.text, result.Fields[0].Text.String())
			assert.Equal(t, each.fixes, fixTexts(result.Fields[0].Fixes))
			assert.Equal(t, `"$.name"`, result.Fields[0].Field.String())
			assert.False(t, result.Fields[0].Graph.Valid)
		})
	}
}

func TestAFieldBreakInTheOtherDirection_KeepsTheRawLine(t *testing.T) {
	result := toResult(t, `{"/pets": {"post": {"request": [{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.name"}}]}}}`)

	assert.Empty(t, result.Fields)
	assert.Equal(t, "property_missing_in_provider (property: $.name)", result.Resources[0].Interactions[0].Lines[0].Text.String())
}

func TestARemovedEndpoint_IsOneLineOfTheWholeResource(t *testing.T) {
	result := toResult(t, `{"/pets/*": {"delete": {
		"200": [{"reason": "provider_resource_removed_but_still_consumed", "role": "provider"}],
		"404": [{"reason": "provider_resource_removed_but_still_consumed", "role": "provider"}, {"reason": "something_new", "role": "provider"}]
	}}}`)

	require.Len(t, result.Resources, 1)
	resource := result.Resources[0]
	assert.Equal(t, map[string]string{"protocol": "rest", "method": "DELETE", "path": "/pets/*"}, resource.Resource)
	assert.Equal(t, breakreport.Phrase{breakreport.Code("DELETE /pets/*")}, resource.Title)
	require.Len(t, resource.Lines, 1)
	assert.Equal(t, "web removed DELETE /pets/*, but api still calls it", resource.Lines[0].Text.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "web", BeingDeployed: true, Action: "keep it until api stops calling it"},
		{Participant: "api", Action: "stop calling it"},
	}, resource.Lines[0].Fixes)
	assert.Equal(t, []model.ReportBreak{{Reason: model.ReasonProviderResourceRemovedButStillConsumed, Role: model.RoleProvider}}, resource.Lines[0].Breaks)
	require.Len(t, resource.Interactions, 1)
	assert.Equal(t, "response 404", resource.Interactions[0].Interaction)
	assert.Equal(t, 2, result.Breaks())
}

func TestResourcesFollowThePathTheMethodAndTheInteraction(t *testing.T) {
	const notFound = `[{"reason": "provider_resource_not_found", "role": "consumer"}]`
	result := toResult(t, `{
		"/pets/*": {"get": {"200": `+notFound+`}},
		"/pets": {"post": {"404": `+notFound+`, "request": `+notFound+`, "201": `+notFound+`}, "get": {"200": `+notFound+`}}
	}`)

	var titles, interactions []string
	for _, resource := range result.Resources {
		titles = append(titles, resource.Title.String())
		for _, interaction := range resource.Interactions {
			interactions = append(interactions, interaction.Interaction)
		}
	}
	assert.Equal(t, []string{"GET /pets", "POST /pets", "GET /pets/*"}, titles)
	assert.Equal(t, []string{"response 200", "request", "response 201", "response 404", "response 200"}, interactions)
}

func TestPlacesFollowThePathTheMethodAndTheInteraction(t *testing.T) {
	const mismatch = `[{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.id", "consumerField": "Pet.id", "consumerPropertyType": "string", "providerPropertyType": "integer"}}]`
	result := toResult(t, `{
		"/pets/*": {"get": {"200": `+mismatch+`}},
		"/pets": {"post": {"404": `+mismatch+`, "201": `+mismatch+`}, "get": {"200": `+mismatch+`}}
	}`)

	require.Len(t, result.Fields, 1)
	assert.Equal(t, []string{
		`GET /pets response 200 at "$.id"`,
		`POST /pets response 201 at "$.id"`,
		`POST /pets response 404 at "$.id"`,
		`GET /pets/* response 200 at "$.id"`,
	}, placeTexts(result.Fields[0].Places))
}

func TestTheWholeBody_IsNamedInWords(t *testing.T) {
	result := toResult(t, `{"/pets": {"get": {"200": [
		{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$", "consumerPropertyType": "string", "providerPropertyType": "integer"}}
	]}}}`)

	assert.Equal(t, breakreport.Phrase{breakreport.Plain("the body")}, result.Fields[0].Field)
	assert.Equal(t, []string{"GET /pets response 200 at the body"}, placeTexts(result.Fields[0].Places))
}

func TestAPlace_NamesTheFieldOfTheOtherSide(t *testing.T) {
	result := toResult(t, `{"/pets": {"get": {"200": [
		{"reason": "property_missing_in_provider", "role": "provider", "details": {"property": "$.tags", "consumerField": "Pet.tags"}}
	]}}}`)

	assert.Equal(t, breakreport.Phrase{breakreport.Code("Pet.tags")}, result.Fields[0].Field)
	assert.Equal(t, breakreport.Phrase{
		breakreport.Code("GET /pets"), breakreport.Plain(" response 200 at "), breakreport.Code(`"$.tags"`),
		breakreport.Plain(" ("), breakreport.Name("api"), breakreport.Plain(": "), breakreport.Code("Pet.tags"), breakreport.Plain(")"),
	}, result.Fields[0].Places[0].At)
	assert.Equal(t, "stop reading it, or handle its absence in the code and mark it optional there", result.Fields[0].Fixes[1].Action)
}

func TestAPropertyPathWithQuotes_IsNotEscaped(t *testing.T) {
	result := toResult(t, `{"/pets": {"get": {"200": [
		{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.owner[\"first.name\"]"}}
	]}}}`)

	assert.Equal(t, `"$.owner["first.name"]"`, result.Fields[0].Field.String())
}

func TestTypesAndMembersAreCode(t *testing.T) {
	result := toResult(t, `{"/pets": {"get": {"200": [
		{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.status", "member": "sold"}},
		{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.status", "consumerPropertyType": "string", "providerPropertyType": "integer"}}
	]}}}`)

	require.Len(t, result.Fields, 2)
	assert.Equal(t, breakreport.Phrase{breakreport.Name("web"), breakreport.Plain(" reads "), breakreport.Code(`"sold"`), breakreport.Plain(", but "), breakreport.Name("api"), breakreport.Plain(" doesn't provide it")}, result.Fields[0].Text)
	assert.Equal(t, breakreport.Phrase{breakreport.Name("web"), breakreport.Plain(" reads it as "), breakreport.Code("string"), breakreport.Plain(", but "), breakreport.Name("api"), breakreport.Plain(" provides "), breakreport.Code("integer")}, result.Fields[1].Text)
}

func TestFieldBlocksFollowTheFieldTheReasonTheTypesAndTheMember(t *testing.T) {
	result := toResult(t, `{"/pets": {"get": {"200": [
		{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.b"}},
		{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.a", "consumerPropertyType": "string", "providerPropertyType": "integer"}},
		{"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.a", "consumerPropertyType": "string", "providerPropertyType": "float"}},
		{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.a", "member": "sold"}},
		{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.a", "member": "adopted"}}
	]}}}`)

	var blocks []string
	for _, field := range result.Fields {
		blocks = append(blocks, field.Field.String()+" "+field.Text.String())
	}
	assert.Equal(t, []string{
		`"$.a" web reads "adopted", but api doesn't provide it`,
		`"$.a" web reads "sold", but api doesn't provide it`,
		`"$.a" web reads it as string, but api provides float`,
		`"$.a" web reads it as string, but api provides integer`,
		`"$.b" web reads it, but api doesn't provide it`,
	}, blocks)
}
