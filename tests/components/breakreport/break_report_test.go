package breakreport_test

import (
	"encoding/json"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	restbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	checkedParticipant = "petstore_web"
	checkEnvironment   = "production"
)

const consumerSideReport = `{
  "petstore_api": {
    "deployable": false,
    "participantVersion": "1.4.0",
    "endpoints": {
      "/pets": {"get": {"200": [
        {"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$[].weight", "consumerField": "Pet.weight", "providerField": "Animal.weight", "consumerPropertyType": "string", "providerPropertyType": "float"}}
      ]}},
      "/pets/*": {"get": {"200": [
        {"reason": "property_type_mismatch", "role": "consumer", "details": {"property": "$.weight", "consumerField": "Pet.weight", "consumerPropertyType": "string", "providerPropertyType": "float"}}
      ]}},
      "/pets/*/adopt": {"post": {"200": [
        {"reason": "provider_resource_interaction_not_found", "role": "consumer", "details": {"providerStatuses": "204, 404"}}
      ]}}
    }
  },
  "petstore_reviews": {
    "deployable": false,
    "participantVersion": null,
    "endpoints": {
      "/reviews": {"get": {"200": [
        {"reason": "provider_resource_not_deployed_in_environment", "role": "consumer"}
      ]}}
    }
  },
  "petstore_users": {"deployable": true, "participantVersion": "3.0.0", "endpoints": {}}
}`

const providerSideReport = `{
  "petstore_web": {
    "deployable": false,
    "participantVersion": "2.2.0",
    "endpoints": {
      "/pets/*/adopt": {"post": {
        "200": [{"reason": "provider_resource_removed_but_still_consumed", "role": "provider"}],
        "404": [{"reason": "provider_resource_removed_but_still_consumed", "role": "provider"}]
      }},
      "/pets": {"get": {
        "200": [{"reason": "provider_resource_interaction_removed_but_still_consumed", "role": "provider", "details": {"providerStatuses": "204"}}],
        "404": [{"reason": "provider_resource_interaction_removed_but_still_consumed", "role": "provider", "details": {"providerStatuses": "204"}}]
      }}
    }
  }
}`

func consumerSideCheck() (model.CompatibilityCheck, []model.CompatibilityCheckResult) {
	check := model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: checkedParticipant},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report:      []byte(consumerSideReport),
	}
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_users", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("3.0.0"), CounterpartParticipantID: null.IntFrom(1), Deployable: true},
		{CounterpartName: "petstore_reviews", Role: model.CounterpartProvider, CounterpartParticipantID: null.IntFrom(1)},
		{CounterpartName: "petstore_api", Role: model.CounterpartBoth, CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(1)},
	}
	return check, results
}

func fromStoredCheck(check model.CompatibilityCheck, results []model.CompatibilityCheckResult) breakreport.Report {
	return breakreport.NewReader([]breakreport.ProtocolSection{restbreakreport.New()}).FromStoredCheck(check, results)
}

func counterpartNamed(t *testing.T, report breakreport.Report, name string) breakreport.Counterpart {
	for _, counterpart := range report.Counterparts {
		if counterpart.Name == name {
			return counterpart
		}
	}
	require.FailNow(t, "counterpart not in the report", name)
	return breakreport.Counterpart{}
}

func restResources(t *testing.T, counterpart breakreport.Counterpart) restbreakreport.Resources {
	for _, protocol := range counterpart.Protocols {
		if resources, ok := protocol.Display.(restbreakreport.Resources); ok {
			return resources
		}
	}
	require.FailNow(t, "counterpart without REST resources", counterpart.Name)
	return restbreakreport.Resources{}
}

func TestCountsOneBreakPerFieldBlockAndPerEndpointBreak(t *testing.T) {
	report := fromStoredCheck(consumerSideCheck())

	assert.True(t, report.Stored)
	assert.Equal(t, 3, report.Breaks)

	api := counterpartNamed(t, report, "petstore_api")
	assert.Equal(t, 2, api.Breaks)
	require.Len(t, restResources(t, api).Fields, 1)
	assert.Len(t, restResources(t, api).Fields[0].Places, 2)
	assert.Equal(t, 1, counterpartNamed(t, report, "petstore_reviews").Breaks)
	assert.Equal(t, 0, counterpartNamed(t, report, "petstore_users").Breaks)
}

func TestSortsCounterpartsByName(t *testing.T) {
	report := fromStoredCheck(consumerSideCheck())

	names := make([]string, 0, len(report.Counterparts))
	for _, counterpart := range report.Counterparts {
		names = append(names, counterpart.Name)
	}
	assert.Equal(t, []string{"petstore_api", "petstore_reviews", "petstore_users"}, names)
}

func TestKeepsTheStoredRoleVersionAndRegistration(t *testing.T) {
	api := counterpartNamed(t, fromStoredCheck(consumerSideCheck()), "petstore_api")

	assert.Equal(t, model.CounterpartBoth, api.Role)
	assert.Equal(t, "1.4.0", api.Version)
	assert.True(t, api.Registered)
	assert.False(t, api.Deployable)
}

func TestFieldBlockMergesPlacesAndNamesTheCounterpartField(t *testing.T) {
	field := restResources(t, counterpartNamed(t, fromStoredCheck(consumerSideCheck()), "petstore_api")).Fields[0]

	assert.Equal(t, "Pet.weight", field.Field)
	assert.Equal(t, model.ReasonPropertyTypeMismatch, field.Reason)
	assert.Equal(t, "petstore_web reads it as string, but petstore_api provides float", field.Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_web", Action: "read it as float", Checked: true},
		{Participant: "petstore_api", Action: "provide it as string there"},
	}, field.Fixes)
	assert.Equal(t, []restbreakreport.Place{
		{Method: "GET", Endpoint: "/pets", Interaction: "response 200", Property: `"$[].weight"`, CounterpartField: "Animal.weight"},
		{Method: "GET", Endpoint: "/pets/*", Interaction: "response 200", Property: `"$.weight"`},
	}, field.Places)
}

func TestEndpointBreakCarriesItsInteractionSentenceAndFixes(t *testing.T) {
	api := counterpartNamed(t, fromStoredCheck(consumerSideCheck()), "petstore_api")

	require.Len(t, restResources(t, api).Endpoints, 1)
	endpoint := restResources(t, api).Endpoints[0]
	assert.Equal(t, "POST", endpoint.Method)
	assert.Equal(t, "/pets/*/adopt", endpoint.Path)
	require.Len(t, endpoint.Breaks, 1)

	broken := endpoint.Breaks[0]
	assert.Equal(t, "response 200", broken.Interaction)
	assert.Equal(t, "petstore_web reads response 200, but petstore_api answers only 204 or 404", broken.Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_web", Action: "read response 204 or 404", Checked: true},
		{Participant: "petstore_api", Action: "answer 200"},
	}, broken.Fixes)
}

func TestNotDeployedBreakHasOnlyTheCounterpartFix(t *testing.T) {
	reviews := counterpartNamed(t, fromStoredCheck(consumerSideCheck()), "petstore_reviews")

	broken := restResources(t, reviews).Endpoints[0].Breaks[0]
	assert.Equal(t, "petstore_web calls GET /reviews, but petstore_reviews is not deployed in production", broken.Sentence.String())
	assert.Equal(t, []breakreport.Fix{{Participant: "petstore_reviews", Action: "deploy it to production first"}}, broken.Fixes)
}

func TestSentenceMarksTheNamesAndTheResource(t *testing.T) {
	sentence := restResources(t, counterpartNamed(t, fromStoredCheck(consumerSideCheck()), "petstore_reviews")).Endpoints[0].Breaks[0].Sentence

	var names, codes []string
	for _, segment := range sentence {
		if segment.IsName() {
			names = append(names, segment.Text)
		}
		if segment.IsCode() {
			codes = append(codes, segment.Text)
		}
	}
	assert.Equal(t, []string{"petstore_web", "petstore_reviews", "production"}, names)
	assert.Equal(t, []string{"GET /reviews"}, codes)
}

func TestRemovedCountsOncePerEndpointAndMethodAndInteractionRemovedOncePerInteraction(t *testing.T) {
	report := fromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: "petstore_api"},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report:      []byte(providerSideReport),
	}, []model.CompatibilityCheckResult{{CounterpartName: "petstore_web", Role: model.CounterpartConsumer, CounterpartVersion: null.StringFrom("2.2.0"), CounterpartParticipantID: null.IntFrom(1)}})

	assert.Equal(t, 3, report.Breaks)

	web := report.Counterparts[0]
	require.Len(t, restResources(t, web).Endpoints, 2)

	interactionRemoved := restResources(t, web).Endpoints[0]
	assert.Equal(t, "/pets", interactionRemoved.Path)
	require.Len(t, interactionRemoved.Breaks, 2)
	assert.Equal(t, "response 200", interactionRemoved.Breaks[0].Interaction)
	assert.Equal(t, "response 404", interactionRemoved.Breaks[1].Interaction)
	assert.Equal(t, restmodel.ReasonProviderResourceInteractionRemovedButStillConsumed, interactionRemoved.Breaks[0].Reason)
	assert.Equal(t, "petstore_api now answers GET /pets only with 204, but petstore_web still reads response 200", interactionRemoved.Breaks[0].Sentence.String())

	removed := restResources(t, web).Endpoints[1]
	assert.Equal(t, "/pets/*/adopt", removed.Path)
	require.Len(t, removed.Breaks, 1)
	assert.Empty(t, removed.Breaks[0].Interaction)
	assert.Equal(t, "petstore_api removed POST /pets/*/adopt, but petstore_web still calls it", removed.Breaks[0].Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_api", Action: "keep it until petstore_web stops calling it", Checked: true},
		{Participant: "petstore_web", Action: "stop calling it"},
	}, removed.Breaks[0].Fixes)
}

func TestProviderSideFieldBreakPutsTheCheckedProviderFixFirst(t *testing.T) {
	report := fromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: "petstore_api"},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report: []byte(`{"petstore_web": {"deployable": false, "participantVersion": "2.2.0", "endpoints": {
			"/pets": {"get": {"200": [{"reason": "property_type_mismatch", "role": "provider", "details": {"property": "$", "consumerField": "Pets", "consumerPropertyType": "array<object>", "providerPropertyType": "object"}}]}}
		}}}`),
	}, []model.CompatibilityCheckResult{{CounterpartName: "petstore_web", Role: model.CounterpartConsumer, CounterpartVersion: null.StringFrom("2.2.0"), CounterpartParticipantID: null.IntFrom(1)}})

	field := restResources(t, report.Counterparts[0]).Fields[0]
	assert.Equal(t, "Pets", field.Field)
	assert.Equal(t, "petstore_api provides it as object, but petstore_web reads array<object>", field.Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_api", Action: "provide it as array<object>", Checked: true},
		{Participant: "petstore_web", Action: "read it as object there"},
	}, field.Fixes)
	assert.Equal(t, []restbreakreport.Place{{Method: "GET", Endpoint: "/pets", Interaction: "response 200", Property: "the body", CounterpartField: "Pets"}}, field.Places)
}

func TestAQuotedNameInAPropertyPath_IsPrintedWithoutEscaping(t *testing.T) {
	report := fromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: checkedParticipant},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report: []byte(`{"petstore_api": {"deployable": false, "participantVersion": "1.4.0", "endpoints": {
			"/pets/*": {"get": {"200": [{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.owner[\"first.name\"]", "consumerField": "Owner[\"first.name\"]", "propertyType": "string"}}]}}
		}}}`),
	}, []model.CompatibilityCheckResult{{CounterpartName: "petstore_api", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(1)}})

	field := restResources(t, report.Counterparts[0]).Fields[0]
	assert.Equal(t, `Owner["first.name"]`, field.Field)
	assert.Equal(t, []restbreakreport.Place{{Method: "GET", Endpoint: "/pets/*", Interaction: "response 200", Property: `"$.owner["first.name"]"`}}, field.Places)
}

func TestDistinctFieldBreaksCountSeparately(t *testing.T) {
	report := fromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: checkedParticipant},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report: []byte(`{"petstore_api": {"deployable": false, "participantVersion": "1.4.0", "endpoints": {
			"/pets": {"get": {"200": [
				{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$[].status", "consumerField": "Pet.status", "propertyType": "string"}},
				{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$[].tag", "consumerField": "Pet.tag", "propertyType": "string"}}
			]}}
		}}}`),
	}, []model.CompatibilityCheckResult{{CounterpartName: "petstore_api", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(1)}})

	assert.Equal(t, 2, report.Breaks)
	assert.Empty(t, restResources(t, report.Counterparts[0]).Endpoints)
	assert.Equal(t, "Pet.status", restResources(t, report.Counterparts[0]).Fields[0].Field)
	assert.Equal(t, "provide it", restResources(t, report.Counterparts[0]).Fields[0].Fixes[1].Action)
}

func TestUnknownBreakFallsBackToItsReasonAndDetails(t *testing.T) {
	report := fromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: checkedParticipant},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report: []byte(`{"petstore_api": {"deployable": false, "participantVersion": "1.4.0", "endpoints": {
			"/pets": {"get": {"200": [{"reason": "property_missing_in_provider", "role": "consumer", "details": {"propertyType": "string"}}]}}
		}}}`),
	}, []model.CompatibilityCheckResult{{CounterpartName: "petstore_api", CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(1)}})

	assert.Equal(t, 1, report.Breaks)
	broken := restResources(t, report.Counterparts[0]).Endpoints[0].Breaks[0]
	assert.Equal(t, "property_missing_in_provider (propertyType: string)", broken.Sentence.String())
	assert.Empty(t, broken.Fixes)
}

func TestCheckWithoutAStoredReportListsTheCounterpartsWithoutCounts(t *testing.T) {
	report := fromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: checkedParticipant},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
	}, []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_reviews", Deployable: true},
		{CounterpartName: "petstore_api", CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(1), CounterpartCurrentName: null.StringFrom("petstore_api")},
	})

	assert.False(t, report.Stored)
	assert.Zero(t, report.Breaks)
	assert.Equal(t, []breakreport.Counterpart{
		{Name: "petstore_api", Version: "1.4.0", Registered: true, ParticipantID: null.IntFrom(1), CurrentName: null.StringFrom("petstore_api")},
		{Name: "petstore_reviews", Deployable: true},
	}, report.Counterparts)
}

func TestUndecodableReportPanics(t *testing.T) {
	assert.Panics(t, func() {
		breakreport.NewReader([]breakreport.ProtocolSection{restbreakreport.New()}).FromStoredCheck(model.CompatibilityCheck{Report: []byte(`[`)}, nil)
	})
}

func TestUndecodableProtocolSectionPanics(t *testing.T) {
	assert.Panics(t, func() {
		fromStoredCheck(model.CompatibilityCheck{
			Participant: model.HistoryParticipant{Name: checkedParticipant},
			Environment: model.HistoryEnvironment{Name: checkEnvironment},
			Report:      []byte(`{"petstore_api": {"endpoints": "not a tree"}}`),
		}, []model.CompatibilityCheckResult{{CounterpartName: "petstore_api", Role: model.CounterpartProvider}})
	})
}

func memberMissingCheck(checked string, counterpart model.CompatibilityCheckResult, report string) breakreport.Report {
	return fromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: checked},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report:      []byte(report),
	}, []model.CompatibilityCheckResult{counterpart})
}

var petstoreAPIAsProvider = model.CompatibilityCheckResult{CounterpartName: "petstore_api", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(1)}

var petstoreWebAsConsumer = model.CompatibilityCheckResult{CounterpartName: "petstore_web", Role: model.CounterpartConsumer, CounterpartVersion: null.StringFrom("2.2.0"), CounterpartParticipantID: null.IntFrom(1)}

func TestMissingResponseValueFromTheConsumerMergesItsPlaces(t *testing.T) {
	report := memberMissingCheck(checkedParticipant, petstoreAPIAsProvider, `{"petstore_api": {"deployable": false, "participantVersion": "1.4.0", "endpoints": {
		"/pets": {"get": {"200": [{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$[].status", "consumerField": "Pet.status", "providerField": "PetRecord.status", "member": "adopted"}}]}},
		"/pets/*": {"get": {"200": [{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.status", "consumerField": "Pet.status", "providerField": "PetRecord.status", "member": "adopted"}}]}}
	}}}`)

	require.Len(t, restResources(t, report.Counterparts[0]).Fields, 1)
	field := restResources(t, report.Counterparts[0]).Fields[0]
	assert.Equal(t, "Pet.status", field.Field)
	assert.Equal(t, model.ReasonPropertyMemberMissingInProvider, field.Reason)
	assert.Equal(t, `petstore_web reads "adopted", but petstore_api doesn't provide it`, field.Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_web", Action: `stop reading "adopted"`, Checked: true},
		{Participant: "petstore_api", Action: `provide "adopted" there`},
	}, field.Fixes)
	assert.Equal(t, []restbreakreport.Place{
		{Method: "GET", Endpoint: "/pets", Interaction: "response 200", Property: `"$[].status"`, CounterpartField: "PetRecord.status"},
		{Method: "GET", Endpoint: "/pets/*", Interaction: "response 200", Property: `"$.status"`, CounterpartField: "PetRecord.status"},
	}, field.Places)
	assert.Equal(t, 1, report.Breaks)
}

func TestTwoMissingValuesOfOneFieldStayInSeparateBlocks(t *testing.T) {
	report := memberMissingCheck(checkedParticipant, petstoreAPIAsProvider, `{"petstore_api": {"deployable": false, "participantVersion": "1.4.0", "endpoints": {
		"/pets": {"get": {"200": [
			{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$[].status", "consumerField": "Pet.status", "providerField": "PetRecord.status", "member": "lost"}},
			{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$[].status", "consumerField": "Pet.status", "providerField": "PetRecord.status", "member": "adopted"}}
		]}},
		"/pets/*": {"get": {"200": [{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.status", "consumerField": "Pet.status", "providerField": "PetRecord.status", "member": "lost"}}]}}
	}}}`)

	fields := restResources(t, report.Counterparts[0]).Fields
	require.Len(t, fields, 2)
	assert.Equal(t, `petstore_web reads "adopted", but petstore_api doesn't provide it`, fields[0].Sentence.String())
	assert.Len(t, fields[0].Places, 1)
	assert.Equal(t, `petstore_web reads "lost", but petstore_api doesn't provide it`, fields[1].Sentence.String())
	assert.Len(t, fields[1].Places, 2)
	assert.Equal(t, 2, report.Breaks)
}

func TestMissingRequestValueFromTheConsumer(t *testing.T) {
	report := memberMissingCheck(checkedParticipant, petstoreAPIAsProvider, `{"petstore_api": {"deployable": false, "participantVersion": "1.4.0", "endpoints": {
		"/pets": {"post": {"request": [{"reason": "property_member_missing_in_provider", "role": "consumer", "details": {"property": "$.status", "consumerField": "Pet.status", "providerField": "Pet.status", "member": "sold"}}]}}
	}}}`)

	field := restResources(t, report.Counterparts[0]).Fields[0]
	assert.Equal(t, `petstore_web sends "sold", but petstore_api doesn't accept it`, field.Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_web", Action: `stop sending "sold"`, Checked: true},
		{Participant: "petstore_api", Action: `accept "sold" there`},
	}, field.Fixes)
	assert.Equal(t, []restbreakreport.Place{{Method: "POST", Endpoint: "/pets", Interaction: "request", Property: `"$.status"`, CounterpartField: "Pet.status"}}, field.Places)
}

func TestMissingValuesFromTheProviderUnderCheck(t *testing.T) {
	report := memberMissingCheck("petstore_api", petstoreWebAsConsumer, `{"petstore_web": {"deployable": false, "participantVersion": "2.2.0", "endpoints": {
		"/pets": {"post": {"request": [{"reason": "property_member_missing_in_provider", "role": "provider", "details": {"property": "$.status", "consumerField": "NewPet.status", "providerField": "NewPetRecord.status", "member": "sold"}}]}},
		"/pets/*": {"get": {"200": [{"reason": "property_member_missing_in_provider", "role": "provider", "details": {"property": "$.status", "consumerField": "Pet.status", "providerField": "PetRecord.status", "member": "adopted"}}]}}
	}}}`)

	fields := restResources(t, report.Counterparts[0]).Fields
	require.Len(t, fields, 2)
	assert.Equal(t, "NewPetRecord.status", fields[0].Field)
	assert.Equal(t, `petstore_api doesn't accept "sold", but petstore_web sends it`, fields[0].Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_api", Action: `accept "sold"`, Checked: true},
		{Participant: "petstore_web", Action: `stop sending "sold" there`},
	}, fields[0].Fixes)
	assert.Equal(t, []restbreakreport.Place{{Method: "POST", Endpoint: "/pets", Interaction: "request", Property: `"$.status"`, CounterpartField: "NewPet.status"}}, fields[0].Places)
	assert.Equal(t, "PetRecord.status", fields[1].Field)
	assert.Equal(t, `petstore_api doesn't provide "adopted", but petstore_web reads it`, fields[1].Sentence.String())
	assert.Equal(t, []breakreport.Fix{
		{Participant: "petstore_api", Action: `provide "adopted"`, Checked: true},
		{Participant: "petstore_web", Action: `stop reading "adopted" there`},
	}, fields[1].Fixes)
	assert.Equal(t, []restbreakreport.Place{{Method: "GET", Endpoint: "/pets/*", Interaction: "response 200", Property: `"$.status"`, CounterpartField: "Pet.status"}}, fields[1].Places)
}

const probeReportKey = "probes"

var probeSectionFiles = fstest.MapFS{
	"probes.css": {Data: []byte(`.probe{}`)},
}

type probeSection struct{}

func (this probeSection) Protocol() model.Protocol {
	return "probe"
}

func (this probeSection) ReportKey() string {
	return probeReportKey
}

func (this probeSection) ToSection(_ breakreport.CheckedCounterpart, tree json.RawMessage) (breakreport.Section, error) {
	var breaks []string
	if tree != nil {
		if err := json.Unmarshal(tree, &breaks); err != nil {
			return breakreport.Section{}, err
		}
	}
	return breakreport.Section{Display: breaks, Breaks: len(breaks)}, nil
}

func (this probeSection) Files() fs.FS {
	return probeSectionFiles
}

func (this probeSection) Template() string {
	return "probe_breaks"
}

const twoSectionsReport = `{
  "petstore_api": {
    "deployable": false,
    "participantVersion": "1.4.0",
    "probes": ["petstore_web pings petstore_api, but it stopped answering"],
    "endpoints": {
      "/pets": {"get": {"200": [{"reason": "provider_resource_not_found", "role": "consumer"}]}}
    }
  },
  "petstore_reviews": {
    "deployable": false,
    "participantVersion": "1.0.0",
    "probes": ["petstore_web pings petstore_reviews, but it stopped answering", "petstore_web pings petstore_reviews twice, but it answers once"],
    "endpoints": {}
  },
  "petstore_users": {"deployable": true, "participantVersion": "3.0.0", "endpoints": {}}
}`

func twoSectionsCheck() breakreport.Report {
	return breakreport.NewReader([]breakreport.ProtocolSection{probeSection{}, restbreakreport.New()}).FromStoredCheck(model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: checkedParticipant},
		Environment: model.HistoryEnvironment{Name: checkEnvironment},
		Report:      []byte(twoSectionsReport),
	}, []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_api", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(1)},
		{CounterpartName: "petstore_reviews", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("1.0.0"), CounterpartParticipantID: null.IntFrom(1)},
		{CounterpartName: "petstore_users", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("3.0.0"), CounterpartParticipantID: null.IntFrom(1), Deployable: true},
	})
}

func reportKeysOf(counterpart breakreport.Counterpart) []string {
	keys := []string{}
	for _, protocol := range counterpart.Protocols {
		keys = append(keys, protocol.ReportKey)
	}
	return keys
}

func TestListsOnlyTheSectionsACounterpartBreaksInOrderedByReportKey(t *testing.T) {
	report := twoSectionsCheck()

	assert.Equal(t, []string{restmodel.ReportKey, probeReportKey}, reportKeysOf(counterpartNamed(t, report, "petstore_api")))
	assert.Equal(t, []string{probeReportKey}, reportKeysOf(counterpartNamed(t, report, "petstore_reviews")))
	assert.Empty(t, reportKeysOf(counterpartNamed(t, report, "petstore_users")))
}

func TestEachListedSectionCarriesItsTemplateAndDisplay(t *testing.T) {
	api := counterpartNamed(t, twoSectionsCheck(), "petstore_api")

	require.Len(t, api.Protocols, 2)
	assert.Equal(t, "rest_resources", api.Protocols[0].Template)
	assert.Equal(t, "/pets", restResources(t, api).Endpoints[0].Path)
	assert.Equal(t, "probe_breaks", api.Protocols[1].Template)
	assert.Equal(t, []string{"petstore_web pings petstore_api, but it stopped answering"}, api.Protocols[1].Display)
}

func TestASecondSectionCountsInTheBreaksOfTheCounterpart(t *testing.T) {
	report := twoSectionsCheck()

	assert.Equal(t, 2, counterpartNamed(t, report, "petstore_api").Breaks)
	assert.Equal(t, 2, counterpartNamed(t, report, "petstore_reviews").Breaks)
	assert.Equal(t, 0, counterpartNamed(t, report, "petstore_users").Breaks)
	assert.Equal(t, 4, report.Breaks)
}

func TestSectionFilesFollowTheReportKeyOrder(t *testing.T) {
	files := breakreport.NewReader([]breakreport.ProtocolSection{probeSection{}, restbreakreport.New()}).SectionFiles()

	require.Len(t, files, 2)
	_, err := fs.Stat(files[0], restmodel.ReportKey+".css")
	assert.NoError(t, err)
	_, err = fs.Stat(files[1], probeReportKey+".css")
	assert.NoError(t, err)
}
