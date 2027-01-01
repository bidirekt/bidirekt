package breakreport_test

import (
	"testing"

	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	restbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
)

func storedCheck(report string) model.CompatibilityCheck {
	check := model.CompatibilityCheck{
		Participant: model.HistoryParticipant{Name: "petstore_web"},
		Version:     "2.3.0",
		Environment: model.HistoryEnvironment{Name: "production"},
	}
	if report != "" {
		check.Report = []byte(report)
	}

	return check
}

func fromStoredCheck(check model.CompatibilityCheck, results []model.CompatibilityCheckResult) breakreport.StoredReport {
	return breakreport.NewReader([]breakreport.ProtocolSection{restbreakreport.New()}).FromStoredCheck(check, results)
}

func TestFromStoredCheck_JoinsEachCounterpartWithWhatItBreaks(t *testing.T) {
	report := fromStoredCheck(storedCheck(`{
		"petstore_users": {"deployable": true, "participantVersion": "3.0.0"},
		"petstore_reviews": {"deployable": false, "participantVersion": null, "endpoints": {"/reviews": {"get": {"200": [{"reason": "provider_resource_not_deployed_in_environment", "role": "consumer"}]}}}},
		"petstore_api": {"deployable": false, "participantVersion": "1.4.0", "endpoints": {"/pets": {"get": {"200": [
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.name"}},
			{"reason": "property_missing_in_provider", "role": "consumer", "details": {"property": "$.tag"}}
		]}}}}
	}`), []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_users", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("3.0.0"), Deployable: true},
		{CounterpartName: "petstore_reviews", Role: model.CounterpartProvider},
		{CounterpartName: "petstore_api", Role: model.CounterpartBoth, CounterpartVersion: null.StringFrom("1.4.0"), CounterpartParticipantID: null.IntFrom(7), CounterpartCurrentName: null.StringFrom("petstore_core")},
	})

	assert.True(t, report.Stored)
	assert.Empty(t, report.NotStored)
	assert.Equal(t, 3, report.Breaks)
	assert.Equal(t, "petstore_web 2.3.0 cannot be deployed to production", report.Verdict.String())

	require.Len(t, report.Counterparts, 3)
	api, reviews, users := report.Counterparts[0], report.Counterparts[1], report.Counterparts[2]
	assert.Equal(t, breakreport.Counterpart{
		Name: "petstore_api", Role: model.CounterpartBoth, Version: "1.4.0", Registered: true, ParticipantID: null.IntFrom(7), CurrentName: null.StringFrom("petstore_core"),
		Breaks: 2, Label: "2 breaks", Result: report.Results["petstore_api"],
	}, api)
	assert.Len(t, api.Result.Fields, 2)
	assert.Equal(t, "petstore_reviews", reviews.Name)
	assert.False(t, reviews.Registered)
	assert.Equal(t, "1 break", reviews.Label)
	assert.Equal(t, "petstore_users", users.Name)
	assert.Equal(t, "Can deploy", users.Label)
}

func TestFromStoredCheck_ABlockedCheckWithoutAReport_SaysItWasNotStored(t *testing.T) {
	report := fromStoredCheck(storedCheck(""), []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_reviews", Role: model.CounterpartProvider, Deployable: true},
		{CounterpartName: "petstore_api", Role: model.CounterpartProvider, CounterpartVersion: null.StringFrom("1.4.0")},
	})

	assert.False(t, report.Stored)
	assert.Equal(t, breakreport.Phrase{breakreport.Plain("Why it broke wasn't stored for this check. Run can-i-deploy again to see it.")}, report.NotStored)
	assert.Zero(t, report.Breaks)
	require.Len(t, report.Counterparts, 2)
	assert.Equal(t, "Blocked", report.Counterparts[0].Label)
	assert.Equal(t, "petstore_api (1.4.0, deployed)", report.Counterparts[0].Result.Header.String())
	assert.Empty(t, report.Counterparts[0].Role)
	assert.Equal(t, "Can deploy", report.Counterparts[1].Label)
}

func TestFromStoredCheck_AnAllowedCheckWithoutAReport_HasNothingToExplain(t *testing.T) {
	check := storedCheck("")
	check.Deployable = true

	report := fromStoredCheck(check, nil)

	assert.Empty(t, report.NotStored)
	assert.Equal(t, "nothing deployed in production to compare with", report.Compared.String())
}
