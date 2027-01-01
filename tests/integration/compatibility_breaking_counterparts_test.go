package integration_test

import (
	"context"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/guregu/null"
)

const breakingCounterpartsContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

func (this *IntegrationSuite) mustPostForBreakingCounterparts(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) recordCheckForBreakingCounterparts(deployable bool, results []model.CompatibilityCheckResult) int64 {
	var check model.CompatibilityCheck
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `
		SELECT p.id, p.name, v.contract_id, v.version, e.id, e.name
		FROM participants p JOIN contract_versions v ON v.participant_id = p.id, environments e
		WHERE p.name = 'petstore_api' AND e.name = 'production'`,
	).Scan(&check.Participant.ID, &check.Participant.Name, &check.ContractID, &check.Version, &check.Environment.ID, &check.Environment.Name))
	check.Deployable = deployable

	repository.NewCompatibilityRepository(this.Components.Databases).RecordCheck(context.Background(), &check, results, nil)

	return check.ID
}

func (this *IntegrationSuite) TestListBreakingCounterparts_SplitsTheBrokenCounterpartsFromTheOnesThatNeedDeploying() {
	this.mustPostForBreakingCounterparts("/api/environments", `{"environment":"production"}`)
	this.mustPostForBreakingCounterparts("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForBreakingCounterparts("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", breakingCounterpartsContract}))
	blocked := this.recordCheckForBreakingCounterparts(false, []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_web", CounterpartVersion: null.StringFrom("2.0.0"), Deployable: false, Role: model.CounterpartConsumer},
		{CounterpartName: "petstore_admin", CounterpartVersion: null.StringFrom("1.0.0"), Deployable: false, Role: model.CounterpartConsumer},
		{CounterpartName: "petstore_mobile", CounterpartVersion: null.StringFrom("3.0.0"), Deployable: true, Role: model.CounterpartConsumer},
		{CounterpartName: "petstore_stock", Deployable: false, Role: model.CounterpartProvider},
	})
	deployable := this.recordCheckForBreakingCounterparts(true, []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_web", CounterpartVersion: null.StringFrom("2.0.0"), Deployable: true, Role: model.CounterpartConsumer},
	})

	breaking := repository.NewCompatibilityRepository(this.Components.Databases).ListBreakingCounterparts(context.Background(), []int64{blocked, deployable})

	this.Equal(model.BlockingCounterparts{Breaks: []string{"petstore_admin", "petstore_web"}, NeedsDeployed: []string{"petstore_stock"}}, breaking[blocked])
	this.Equal(model.BlockingCounterparts{}, breaking[deployable])
}

func (this *IntegrationSuite) TestListBreakingCounterparts_AreNoneWithoutChecks() {
	this.Empty(repository.NewCompatibilityRepository(this.Components.Databases).ListBreakingCounterparts(context.Background(), nil))
}
