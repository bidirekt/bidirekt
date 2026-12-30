package environmentusage_test

import (
	"encoding/json"
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/environmentusage"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToRunningBodies_NamesEachParticipantAndItsVersion(t *testing.T) {
	body, err := json.Marshal(environmentusage.ToRunningBodies([]model.RunningParticipant{
		{Participant: model.Participant{ID: 1, Name: "orders"}, Version: "2.0.0"},
		{Participant: model.Participant{ID: 2, Name: "pay"}, Version: "1.4.0"},
	}))

	require.NoError(t, err)
	assert.JSONEq(t, `[{"participant":"orders","version":"2.0.0"},{"participant":"pay","version":"1.4.0"}]`, string(body))
}

func TestToRunningBodies_AnswersAListEvenWhenNothingRuns(t *testing.T) {
	body, err := json.Marshal(environmentusage.ToRunningBodies(nil))

	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(body))
}

func TestToRunningRows_LinksToTheParticipantItsVersionAndItsDecommissionThere(t *testing.T) {
	rows := environmentusage.ToRunningRows(7, []model.RunningParticipant{
		{Participant: model.Participant{ID: 1, Name: "pay"}, Version: "1.4.0"},
		{Participant: model.Participant{ID: 2, Name: "web"}, Version: ".."},
	})

	assert.Equal(t, []environmentusage.RunningRow{
		{
			Participant:     "pay",
			ParticipantURL:  "/participants/pay",
			Version:         "1.4.0",
			VersionURL:      "/participants/pay/versions/1.4.0",
			DecommissionURL: "/participants/pay/environments/7/decommission",
		},
		{
			Participant:     "web",
			ParticipantURL:  "/participants/web",
			Version:         "..",
			DecommissionURL: "/participants/web/environments/7/decommission",
		},
	}, rows)
}
