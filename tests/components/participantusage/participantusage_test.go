package participantusage_test

import (
	"encoding/json"
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/participantusage"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToDependentBodies_AnswersAListEvenWithoutEnvironments(t *testing.T) {
	body, err := json.Marshal(participantusage.ToDependentBodies([]model.ParticipantDependent{
		{Name: "petstore_admin", NewestPublished: true},
		{Name: "petstore_web", Environments: []string{"staging", "production"}},
	}))

	require.NoError(t, err)
	assert.JSONEq(t, `[
		{"participant":"petstore_admin","environments":[],"newestPublished":true},
		{"participant":"petstore_web","environments":["staging","production"],"newestPublished":false}
	]`, string(body))
}

func TestToBrokenGraphBodies_NamesTheGraphAndItsEnvironment(t *testing.T) {
	body, err := json.Marshal(participantusage.ToBrokenGraphBodies([]model.BrokenGraph{
		{Name: "store", Environment: model.Environment{ID: 7, Name: "production"}, Errors: []string{"cause"}},
	}))

	require.NoError(t, err)
	assert.JSONEq(t, `[{"graph":"store","environment":"production","errors":["cause"]}]`, string(body))
}

func TestToSection_SaysWhyEachDependentCountsAndLinksToIt(t *testing.T) {
	brokenGraphs := []model.BrokenGraph{{Name: "store", Environment: model.Environment{ID: 7, Name: "production"}, Errors: []string{"cause"}}}

	section := participantusage.ToSection([]model.ParticipantDependent{
		{Name: "petstore_admin", NewestPublished: true},
		{Name: "petstore_web", Environments: []string{"staging", "production"}, NewestPublished: true},
	}, brokenGraphs)

	assert.Equal(t, participantusage.Section{
		Dependents: []participantusage.DependentRow{
			{Name: "petstore_admin", URL: "/participants/petstore_admin", Reasons: "newest published"},
			{Name: "petstore_web", URL: "/participants/petstore_web", Reasons: "running in staging, production · newest published"},
		},
		BrokenGraphs: brokenGraphs,
	}, section)
}
