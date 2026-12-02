package integration_test

import (
	"context"
	"net/http"

	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
)

const breakingCounterpartsContract = `provides:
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
		SELECT p.id, v.contract_id, v.version, e.id, e.name
		FROM participants p JOIN contract_versions v ON v.participant_id = p.id, environments e
		WHERE p.name = 'petstore_api' AND e.name = 'production'`,
	).Scan(&check.ParticipantID, &check.ContractID, &check.Version, &check.EnvironmentID, &check.EnvironmentName))
	check.Deployable = deployable

	repository.NewCompatibilityRepository(this.Pool).RecordCheck(context.Background(), &check, results, nil)

	return check.ID
}

func (this *IntegrationSuite) TestListBreakingCounterparts_AreTheSortedCounterpartsEachCheckIsNotDeployableWith() {
	this.mustPostForBreakingCounterparts("/api/environments", `{"environment":"production"}`)
	this.mustPostForBreakingCounterparts("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForBreakingCounterparts("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", breakingCounterpartsContract}))
	blocked := this.recordCheckForBreakingCounterparts(false, []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_web", Deployable: false, Role: model.CounterpartConsumer},
		{CounterpartName: "petstore_admin", Deployable: false, Role: model.CounterpartConsumer},
		{CounterpartName: "petstore_mobile", Deployable: true, Role: model.CounterpartConsumer},
	})
	deployable := this.recordCheckForBreakingCounterparts(true, []model.CompatibilityCheckResult{
		{CounterpartName: "petstore_web", Deployable: true, Role: model.CounterpartConsumer},
	})

	breaking := repository.NewCompatibilityRepository(this.Pool).ListBreakingCounterparts(context.Background(), []int64{blocked, deployable})

	this.Equal([]string{"petstore_admin", "petstore_web"}, breaking[blocked])
	this.Empty(breaking[deployable])
}

func (this *IntegrationSuite) TestListBreakingCounterparts_AreNoneWithoutChecks() {
	this.Empty(repository.NewCompatibilityRepository(this.Pool).ListBreakingCounterparts(context.Background(), nil))
}
