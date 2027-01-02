package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

const overviewDaysContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

type overviewDaysAnswer struct {
	Days []struct {
		Day time.Time `json:"day"`
	} `json:"days"`
	Recorded struct {
		Checks      bool `json:"checks"`
		Deployments bool `json:"deployments"`
	} `json:"recorded"`
}

func (this *IntegrationSuite) overviewDaysPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) overviewDaysRead() (answer overviewDaysAnswer) {
	status, body := this.get("/api/show-overview")
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), &answer))

	return answer
}

func (this *IntegrationSuite) TestShowOverviewDays_TheApiAnswersThirtyDaysUpToToday() {
	this.overviewDaysPost("/api/environments", `{"environment":"production"}`)
	this.overviewDaysPost("/api/participants", `{"participant":"api"}`)

	answer := this.overviewDaysRead()

	this.Require().Len(answer.Days, 30)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for index, day := range answer.Days {
		this.True(today.AddDate(0, 0, index-29).Equal(day.Day), day.Day)
	}
}

func (this *IntegrationSuite) TestShowOverviewDays_RecordedSaysWhetherAnyCheckAndAnyDeploymentWasEverRecorded() {
	const place = `{"participant":"api","version":"1.0.0","environment":"production"}`
	this.overviewDaysPost("/api/environments", `{"environment":"production"}`)
	this.overviewDaysPost("/api/participants", `{"participant":"api"}`)
	this.overviewDaysPost("/api/contracts", this.publishBody("api", "1.0.0", contractFragment{"contract.yaml", overviewDaysContract}))
	recorded := func() [2]bool {
		answer := this.overviewDaysRead()
		return [2]bool{answer.Recorded.Checks, answer.Recorded.Deployments}
	}

	this.Equal([2]bool{false, false}, recorded())

	this.overviewDaysPost("/api/can-i-deploy", place)
	this.Equal([2]bool{true, false}, recorded())

	this.overviewDaysPost("/api/deployments", place)
	_, err := this.Pool.Exec(context.Background(), `UPDATE deployments SET deployed_at = now() - interval '1 year'`)
	this.Require().NoError(err)
	this.Equal([2]bool{true, true}, recorded(), "however long ago")
}
