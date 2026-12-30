package integration_test

import (
	"context"
	"net/http"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const versionStateAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`

const versionStateWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
`

func (this *IntegrationSuite) mustPostForVersionState(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) deployForVersionState(participant, version, environment string) {
	this.mustPostForVersionState("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) idForVersionState(query, name string) int64 {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), query, name).Scan(&id))

	return id
}

func (this *IntegrationSuite) TestVersionStateRepository_ListsTheNewestVersionOfEveryPublishedParticipantInEveryEnvironment() {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForVersionState("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"petstore_web", "petstore_api", "petstore_admin"} {
		this.mustPostForVersionState("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", versionStateAPIContract}))
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"contract.yaml", versionStateAPIContract}))
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"contract.yaml", versionStateWebContract}))
	this.deployForVersionState("petstore_api", "2.0.0", "staging")
	this.deployForVersionState("petstore_api", "2.0.0", "production")
	this.deployForVersionState("petstore_api", "1.0.0", "production")
	for range 2 {
		this.mustPostForVersionState("/api/can-i-deploy", `{"participant":"petstore_api","version":"2.0.0","environment":"production"}`)
	}

	var latestCheck model.StateCheck
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT id, deployable, created_at FROM compatibility_checks ORDER BY id DESC LIMIT 1`,
	).Scan(&latestCheck.ID, &latestCheck.Deployable, &latestCheck.CreatedAt))

	api := model.Participant{ID: this.idForVersionState(`SELECT id FROM participants WHERE name = $1`, "petstore_api"), Name: "petstore_api"}
	web := model.Participant{ID: this.idForVersionState(`SELECT id FROM participants WHERE name = $1`, "petstore_web"), Name: "petstore_web"}
	staging := model.Environment{ID: this.idForVersionState(`SELECT id FROM environments WHERE name = $1`, "staging"), Name: "staging"}
	production := model.Environment{ID: this.idForVersionState(`SELECT id FROM environments WHERE name = $1`, "production"), Name: "production"}

	states := repository.NewVersionStateRepository(this.Components.Databases).ListNewestVersionStates(context.Background())

	this.Require().Len(states, 4)
	var stagingDeployedAt time.Time
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT deployed_at FROM current_deployments WHERE participant_id = $1 AND environment_id = $2`, api.ID, staging.ID,
	).Scan(&stagingDeployedAt))
	this.True(stagingDeployedAt.Equal(states[0].DeployedAt))
	states[0].DeployedAt = time.Time{}
	this.Equal(model.VersionState{Participant: api, Version: "2.0.0", Environment: staging, Running: true, RunningVersion: "2.0.0", RanBefore: true, CanDecommission: true}, states[0])
	this.Equal(api, states[1].Participant)
	this.Equal("2.0.0", states[1].Version)
	this.Equal(production, states[1].Environment)
	this.False(states[1].Running)
	this.Equal("1.0.0", states[1].RunningVersion)
	this.True(states[1].DeployedAt.IsZero())
	this.True(states[1].RanBefore)
	this.Require().NotNil(states[1].LatestCheck)
	this.Equal(latestCheck.ID, states[1].LatestCheck.ID)
	this.Equal(latestCheck.Deployable, states[1].LatestCheck.Deployable)
	this.True(latestCheck.CreatedAt.Equal(states[1].LatestCheck.CreatedAt))
	this.Equal(model.VersionState{Participant: web, Version: "1.0.0", Environment: staging}, states[2])
	this.Equal(model.VersionState{Participant: web, Version: "1.0.0", Environment: production}, states[3])
}

func (this *IntegrationSuite) TestVersionStateRepository_WithoutEnvironmentsListsNothing() {
	this.mustPostForVersionState("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", versionStateAPIContract}))

	this.Empty(repository.NewVersionStateRepository(this.Components.Databases).ListNewestVersionStates(context.Background()))
}

func (this *IntegrationSuite) TestVersionStateRepository_ListsTheStatesOfAnyVersionInEveryEnvironment() {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForVersionState("/api/environments", `{"environment":"`+environment+`"}`)
	}
	this.mustPostForVersionState("/api/participants", `{"participant":"petstore_api"}`)
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", versionStateAPIContract}))
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_api", "2.0.0", contractFragment{"contract.yaml", versionStateAPIContract}))
	this.deployForVersionState("petstore_api", "1.0.0", "staging")
	this.deployForVersionState("petstore_api", "2.0.0", "staging")
	this.deployForVersionState("petstore_api", "1.0.0", "production")
	api := model.Participant{ID: this.idForVersionState(`SELECT id FROM participants WHERE name = $1`, "petstore_api"), Name: "petstore_api"}

	states := repository.NewVersionStateRepository(this.Components.Databases).ListVersionStates(context.Background(), api.ID, "1.0.0")

	this.Require().Len(states, 2)
	this.Equal("staging", states[0].Environment.Name)
	this.False(states[0].Running)
	this.Equal("2.0.0", states[0].RunningVersion)
	this.True(states[0].RanBefore)
	this.Equal(model.VersionNotDeployed, states[0].ToVersionPageState())
	this.Equal("production", states[1].Environment.Name)
	this.True(states[1].Running)
	this.False(states[1].DeployedAt.IsZero())
	this.Equal("1.0.0", states[1].Version)
	this.Empty(repository.NewVersionStateRepository(this.Components.Databases).ListVersionStates(context.Background(), api.ID, "9.9.9"))
}

func (this *IntegrationSuite) TestVersionStateRepository_ListsTheNewestVersionOfEveryPublishedParticipantInOneEnvironment() {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForVersionState("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"petstore_web", "petstore_api"} {
		this.mustPostForVersionState("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_api", "1.0.0", contractFragment{"contract.yaml", versionStateAPIContract}))
	this.mustPostForVersionState("/api/contracts", this.publishBody("petstore_web", "1.0.0", contractFragment{"contract.yaml", versionStateWebContract}))
	this.deployForVersionState("petstore_api", "1.0.0", "production")
	production := model.Environment{ID: this.idForVersionState(`SELECT id FROM environments WHERE name = $1`, "production"), Name: "production"}

	states := repository.NewVersionStateRepository(this.Components.Databases).ListNewestVersionStatesIn(context.Background(), production.ID)

	this.Require().Len(states, 2)
	this.Equal("petstore_api", states[0].Participant.Name)
	this.Equal(production, states[0].Environment)
	this.True(states[0].Running)
	this.Equal("petstore_web", states[1].Participant.Name)
	this.Equal(production, states[1].Environment)
	this.False(states[1].Running)
	this.Empty(states[1].RunningVersion)
}
