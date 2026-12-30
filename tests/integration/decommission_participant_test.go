package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/jackc/pgx/v5"
)

const (
	decommissionReaderEmail    = "decommission-reader@x.com"
	decommissionReaderPassword = "decommission-reader-correct-horse"

	decommissionAPIContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
`
	decommissionAPIWithoutPets = `contract: bidirekt
provides:
  rest:
    /orders:
      get:
        responses:
          200: ~
`
	decommissionWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
`
	decommissionConsumesNobody = `contract: bidirekt
provides:
  rest:
    /config:
      get:
        responses:
          200: ~
`
)

var decommissionTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

func (this *IntegrationSuite) mustPostForDecommission(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s %s: %s", path, body, response)
}

func (this *IntegrationSuite) publishForDecommission(participant, version, content string) {
	this.mustPostForDecommission("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) deployForDecommission(participant, version string, environments ...string) {
	for _, environment := range environments {
		this.mustPostForDecommission("/api/deployments", decommissionTarget(participant, version, environment))
	}
}

func decommissionTarget(participant, version, environment string) string {
	return fmt.Sprintf(`{"participant":%q,"version":%q,"environment":%q}`, participant, version, environment)
}

// setUpDecommission registers staging (1) and production (2), petstore_api (1), which published 1.0.0 and runs nowhere,
// and petstore_web (2), which consumes it and runs nowhere.
func (this *IntegrationSuite) setUpDecommission() {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForDecommission("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"petstore_api", "petstore_web"} {
		this.mustPostForDecommission("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishForDecommission("petstore_api", "1.0.0", decommissionAPIContract)
	this.publishForDecommission("petstore_web", "1.0.0", decommissionWebContract)
}

func (this *IntegrationSuite) postAsAdminForDecommission(path, body string) (status int, response string) {
	status, _, response = this.postWithToken(path, this.signInToApi(suiteAdminEmail, suiteAdminSecret), body)

	return status, response
}

func (this *IntegrationSuite) decommission(participant string, environmentID int64) {
	status, body := this.postAsAdminForDecommission("/api/decommission-participant", fmt.Sprintf(`{"participant":%q,"environmentId":%d}`, participant, environmentID))
	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"participant decommissioned"}`, body)
}

func (this *IntegrationSuite) reactivate(participant string, decommissionID int64) {
	status, body := this.postAsAdminForDecommission("/api/reactivate-participant", fmt.Sprintf(`{"participant":%q,"decommissionId":%d}`, participant, decommissionID))
	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"participant reactivated"}`, body)
}

func (this *IntegrationSuite) execForDecommission(query string, arguments ...any) {
	_, err := this.Pool.Exec(context.Background(), query, arguments...)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) isDecommissionedEverywhere(participant string) (decommissioned bool) {
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT decommissioned FROM participants WHERE name = $1`, participant).Scan(&decommissioned))

	return decommissioned
}

func (this *IntegrationSuite) assertRefusedForDecommission(path, body, message string) {
	tables := []string{"contract_versions", "contracts", "deployments", "current_deployments", "compatibility_checks", "compatibility_check_results"}
	before := map[string]int{}
	for _, table := range tables {
		before[table] = this.countRows(table)
	}

	status, response := this.post(path, body)

	this.Equal(http.StatusConflict, status, path+" "+body)
	this.JSONEq(`{"message":"`+message+`"}`, response, path+" "+body)
	for _, table := range tables {
		this.Equal(before[table], this.countRows(table), "rows of %s after %s", table, path)
	}
}

func (this *IntegrationSuite) TestDecommission_TakesItOutOfTheEnvironmentAndStoresTheChange() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")

	this.decommission("petstore_api", 1)

	rows, err := this.Pool.Query(context.Background(), `SELECT environment_id::text || ' ' || version FROM current_deployments`)
	this.Require().NoError(err)
	running, err := pgx.CollectRows(rows, pgx.RowTo[string])
	this.Require().NoError(err)
	this.Equal([]string{"2 1.0.0"}, running)
	this.Equal(2, this.countRows("deployments"))
	this.False(this.isDecommissionedEverywhere("petstore_api"))

	var environmentID int64
	var environmentName string
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT environment_id, environment_name FROM decommissions WHERE participant_id = 1`).Scan(&environmentID, &environmentName))
	this.EqualValues(1, environmentID)
	this.Equal("staging", environmentName)

	this.decommission("petstore_api", 2)
	this.True(this.isDecommissionedEverywhere("petstore_api"))

	this.reactivate("petstore_api", 1)
	this.False(this.isDecommissionedEverywhere("petstore_api"))
	this.Equal(1, this.countRows("decommissions"))
	this.Equal(0, this.countRows("current_deployments"))

	rows, err = this.Pool.Query(context.Background(), `
		SELECT kind || ' ' || participant_id || ' ' || participant_name || ' ' || environment_id || ' ' || environment_name
		FROM registry_changes ORDER BY id`)
	this.Require().NoError(err)
	changes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	this.Require().NoError(err)
	this.Equal([]string{
		"participant_decommissioned 1 petstore_api 1 staging",
		"participant_decommissioned 1 petstore_api 2 production",
		"participant_reactivated 1 petstore_api 1 staging",
	}, changes)
}

func (this *IntegrationSuite) TestDecommission_EverywhereOutlivesTheDeletionOfAnEnvironment() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	this.decommission("petstore_api", 1)
	this.decommission("petstore_api", 2)

	this.execForDecommission(`DELETE FROM environments WHERE id = 1`)
	this.True(this.isDecommissionedEverywhere("petstore_api"))

	this.reactivate("petstore_api", 1)
	this.True(this.isDecommissionedEverywhere("petstore_api"), "production, where it ran, is still decommissioned")

	this.execForDecommission(`DELETE FROM environments WHERE id = 2`)
	this.True(this.isDecommissionedEverywhere("petstore_api"))

	this.reactivate("petstore_api", 2)
	this.False(this.isDecommissionedEverywhere("petstore_api"), "no decommission is left")

	var environmentName string
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT environment_name FROM registry_changes WHERE kind = 'participant_reactivated' AND environment_id IS NULL ORDER BY id DESC LIMIT 1`).Scan(&environmentName))
	this.Equal("production", environmentName)
}

func (this *IntegrationSuite) TestDecommission_ALivingEnvironmentThatIsNotDecommissionedKeepsItActive() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	this.decommission("petstore_api", 1)

	this.execForDecommission(`DELETE FROM environments WHERE id = 1`)

	this.False(this.isDecommissionedEverywhere("petstore_api"))
	this.publishForDecommission("petstore_api", "2.0.0", decommissionAPIWithoutPets)
}

func (this *IntegrationSuite) TestDecommission_AReactivationIsUndoneByDecommissioningAgain() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging")
	this.decommission("petstore_api", 1)
	this.reactivate("petstore_api", 1)

	this.decommission("petstore_api", 1)

	this.True(this.isDecommissionedEverywhere("petstore_api"))
	this.Equal(1, this.countRows("decommissions"))
}

func (this *IntegrationSuite) TestDecommission_InOneEnvironment_RefusesOnlyThatOne() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	this.decommission("petstore_api", 1)

	for _, path := range []string{"/api/can-i-deploy", "/api/deployments"} {
		this.assertRefusedForDecommission(path, decommissionTarget("petstore_api", "1.0.0", "staging"), "petstore_api is decommissioned in staging")
	}

	this.publishForDecommission("petstore_api", "2.0.0", decommissionAPIContract)
	this.mustPostForDecommission("/api/can-i-deploy", decommissionTarget("petstore_api", "2.0.0", "production"))
	this.deployForDecommission("petstore_api", "2.0.0", "production")

	for path, message := range map[string]string{"/api/can-i-deploy": "contract not found", "/api/deployments": "version not found"} {
		status, body := this.post(path, decommissionTarget("petstore_api", "9.9.9", "staging"))
		this.Equal(http.StatusNotFound, status)
		this.JSONEq(`{"message":"`+message+`"}`, body)
	}
}

func (this *IntegrationSuite) TestDecommission_Everywhere_RefusesEverythingBeforeAnythingElse() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging")
	this.decommission("petstore_api", 1)
	this.mustPostForDecommission("/api/environments", `{"environment":"qa"}`)

	for _, path := range []string{"/api/can-i-deploy", "/api/deployments"} {
		for _, target := range []string{
			decommissionTarget("petstore_api", "1.0.0", "staging"),
			decommissionTarget("petstore_api", "1.0.0", "production"),
			decommissionTarget("petstore_api", "1.0.0", "qa"),
			decommissionTarget("petstore_api", "1.0.0", "nowhere"),
			decommissionTarget("petstore_api", "9.9.9", "staging"),
		} {
			this.assertRefusedForDecommission(path, target, "petstore_api is decommissioned")
		}
	}
	for name, content := range map[string]string{"new": decommissionAPIWithoutPets, "stored": decommissionAPIContract, "invalid": "provides: ["} {
		version := "2.0.0"
		if name == "stored" {
			version = "1.0.0"
		}
		this.assertRefusedForDecommission("/api/contracts", this.publishBody("petstore_api", version, contractFragment{"contract.yaml", content}), "petstore_api is decommissioned")
	}

	this.reactivate("petstore_api", 1)
	this.publishForDecommission("petstore_api", "2.0.0", decommissionAPIWithoutPets)
	this.deployForDecommission("petstore_api", "2.0.0", "staging", "qa")
}

func (this *IntegrationSuite) TestDecommission_ValidateIsNotRefused() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging")
	this.decommission("petstore_api", 1)

	status, body := this.post("/api/contracts/validate", this.publishBody("petstore_api", "2.0.0", contractFragment{"contract.yaml", decommissionAPIContract}))

	this.NotEqual(http.StatusConflict, status, body)
	this.NotContains(body, "decommissioned")
}

func (this *IntegrationSuite) TestDecommission_TheWritesRefuseUnderTheLockToo() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	ctx := context.Background()
	participant := &model.Participant{ID: 1, Name: "petstore_api"}
	deployments := repository.NewDeploymentRepository(this.Components.Databases)
	insertIn := func(environment *model.Environment) repository.InsertDeploymentOutcome {
		return deployments.Insert(ctx, model.NewDeployment(participant, "1.0.0", environment))
	}
	publish := func() repository.PublishOutcome {
		return repository.NewContractRepository(this.Components.Databases, repository.Protocols{}).Publish(ctx,
			&model.UploadedContract{ParticipantID: 1, ParticipantName: "petstore_api", Version: "1.0.0"},
			func(*model.PersistedContract) model.ContractDiff { return model.ContractDiff{} },
			func([]model.ContractFile) bool { return true },
		).Outcome
	}
	staging, production := &model.Environment{ID: 1, Name: "staging"}, &model.Environment{ID: 2, Name: "production"}

	this.Equal(repository.DeploymentAlreadyCurrent, insertIn(staging))
	this.decommission("petstore_api", 1)
	this.Equal(repository.DeploymentDecommissionedInEnvironment, insertIn(staging))
	this.Equal(repository.DeploymentAlreadyCurrent, insertIn(production))
	this.Equal(repository.Published, publish())

	this.decommission("petstore_api", 2)
	this.Equal(repository.DeploymentDecommissioned, insertIn(staging))
	this.Equal(repository.DeploymentDecommissioned, insertIn(production))
	this.Equal(repository.PublishDecommissioned, publish())
	this.Equal(2, this.countRows("deployments"))
	this.Equal(0, this.countRows("current_deployments"))
}

func (this *IntegrationSuite) TestDecommission_ADeploymentAfterAReactivationIsNotARollbackOfWhatRanBefore() {
	this.setUpDecommission()
	this.publishForDecommission("petstore_api", "2.0.0", decommissionAPIWithoutPets)
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	this.deployForDecommission("petstore_api", "2.0.0", "staging", "production")
	this.decommission("petstore_api", 1)
	this.reactivate("petstore_api", 1)
	deploy := func(version, environment string) string {
		status, body := this.post("/api/deployments", decommissionTarget("petstore_api", version, environment))
		this.Require().Equal(http.StatusOK, status, body)

		return body
	}

	this.JSONEq(`{"message":"deployment recorded"}`, deploy("2.0.0", "staging"))
	this.JSONEq(`{"message":"deployment recorded"}`, deploy("1.0.0", "staging"))
	this.JSONEq(`{"message":"deployment rolled back"}`, deploy("2.0.0", "staging"), "it ran there after the decommission")
	this.JSONEq(`{"message":"deployment rolled back"}`, deploy("1.0.0", "production"), "the other environment had no decommission")
}

func (this *IntegrationSuite) TestDecommission_ItsConsumersGetNoAndItsProvidersAreNoLongerProtected() {
	this.setUpDecommission()
	this.publishForDecommission("petstore_api", "2.0.0", decommissionAPIWithoutPets)
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	this.deployForDecommission("petstore_web", "1.0.0", "staging", "production")
	deployable := func(participant, version, environment string) bool {
		status, body := this.post("/api/can-i-deploy", decommissionTarget(participant, version, environment))
		this.Require().Equal(http.StatusOK, status, body)
		var answer struct {
			Deployable bool `json:"deployable"`
		}
		this.Require().NoError(json.Unmarshal([]byte(body), &answer))

		return answer.Deployable
	}
	this.Require().False(deployable("petstore_api", "2.0.0", "staging"))
	this.Require().True(deployable("petstore_web", "1.0.0", "production"))

	this.decommission("petstore_web", 1)
	this.True(deployable("petstore_api", "2.0.0", "staging"))
	this.False(deployable("petstore_api", "2.0.0", "production"))

	this.decommission("petstore_api", 2)
	this.False(deployable("petstore_web", "1.0.0", "production"))
}

func (this *IntegrationSuite) showDecommission(query string) (status int, body string) {
	status, _, body = this.getWithToken("/api/show-participant-decommission"+query, this.signInToApi(suiteAdminEmail, suiteAdminSecret))

	return status, body
}

func (this *IntegrationSuite) TestShowParticipantDecommission_ListsOnlyWhoRunsThereAndDependsOnIt() {
	this.setUpDecommission()
	for _, participant := range []string{"petstore_admin", "petstore_kiosk", "petstore_config"} {
		this.mustPostForDecommission("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	this.deployForDecommission("petstore_web", "1.0.0", "staging", "production")
	this.publishForDecommission("petstore_web", "2.0.0", decommissionConsumesNobody)
	this.publishForDecommission("petstore_admin", "1.0.0", decommissionWebContract)
	this.deployForDecommission("petstore_admin", "1.0.0", "production")
	this.publishForDecommission("petstore_kiosk", "1.0.0", decommissionWebContract)
	this.publishForDecommission("petstore_config", "1.0.0", decommissionConsumesNobody)
	this.deployForDecommission("petstore_config", "1.0.0", "staging")

	status, body := this.showDecommission("?participant=petstore_api&environmentId=1")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
		"message": "participant decommission",
		"participant": "petstore_api",
		"environment": {"id": 1, "name": "staging"},
		"version": "1.0.0",
		"dependents": [{"participant": "petstore_web", "environments": ["staging"], "newestPublished": false}],
		"brokenGraphs": []
	}`, body)
	this.Equal(0, this.countRows("decommissions"))

	this.decommission("petstore_api", 1)
	this.reactivate("petstore_api", 1)
	status, body = this.showDecommission("?participant=petstore_api&environmentId=1")
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
		"message": "participant decommission",
		"participant": "petstore_api",
		"environment": {"id": 1, "name": "staging"},
		"version": null,
		"dependents": [],
		"brokenGraphs": []
	}`, body)
}

func (this *IntegrationSuite) TestDecommissionApi_AnswersEveryRefusal() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging")
	this.decommission("petstore_api", 1)

	for query, expected := range map[string]struct {
		status  int
		message string
	}{
		"":                                  {http.StatusBadRequest, "invalid name"},
		"?participant=Pets&environmentId=1": {http.StatusBadRequest, "invalid name"},
		"?participant=petstore_api":         {http.StatusBadRequest, "invalid environmentId"},
		"?participant=petstore_api&environmentId=0":   {http.StatusBadRequest, "invalid environmentId"},
		"?participant=petstore_x&environmentId=1":     {http.StatusNotFound, "participant not found"},
		"?participant=petstore_api&environmentId=9":   {http.StatusNotFound, "environment not found"},
		"?participant=petstore_api&environmentId=2":   {http.StatusConflict, "participant never ran in this environment"},
		"?participant=petstore_api&environmentId=1":   {http.StatusConflict, "participant is already decommissioned in this environment"},
		"?participant=petstore_api&environmentId=abc": {http.StatusBadRequest, "invalid environmentId"},
	} {
		status, body := this.showDecommission(query)
		this.Equal(expected.status, status, query)
		this.JSONEq(`{"message":"`+expected.message+`"}`, body, query)
	}

	for _, refused := range []struct {
		path, body string
		status     int
		message    string
	}{
		{"/api/decommission-participant", `{`, http.StatusBadRequest, "decommission participant invalid input"},
		{"/api/decommission-participant", `{"participant":"petstore_api"}`, http.StatusBadRequest, "decommission participant invalid input"},
		{"/api/decommission-participant", `{"participant":"petstore_api","environmentId":"1"}`, http.StatusBadRequest, "decommission participant invalid input"},
		{"/api/decommission-participant", `{"participant":"Pets","environmentId":1}`, http.StatusBadRequest, "decommission participant invalid input"},
		{"/api/decommission-participant", `{"participant":"petstore_x","environmentId":1}`, http.StatusNotFound, "participant not found"},
		{"/api/decommission-participant", `{"participant":"petstore_api","environmentId":9}`, http.StatusNotFound, "environment not found"},
		{"/api/decommission-participant", `{"participant":"petstore_api","environmentId":2}`, http.StatusConflict, "participant never ran in this environment"},
		{"/api/decommission-participant", `{"participant":"petstore_api","environmentId":1}`, http.StatusConflict, "participant is already decommissioned in this environment"},
		{"/api/reactivate-participant", `{`, http.StatusBadRequest, "reactivate participant invalid input"},
		{"/api/reactivate-participant", `{"participant":"petstore_api"}`, http.StatusBadRequest, "reactivate participant invalid input"},
		{"/api/reactivate-participant", `{"participant":"Pets","decommissionId":1}`, http.StatusBadRequest, "reactivate participant invalid input"},
		{"/api/reactivate-participant", `{"participant":"petstore_x","decommissionId":1}`, http.StatusNotFound, "participant not found"},
		{"/api/reactivate-participant", `{"participant":"petstore_api","decommissionId":9}`, http.StatusNotFound, "decommission not found"},
		{"/api/reactivate-participant", `{"participant":"petstore_web","decommissionId":1}`, http.StatusNotFound, "decommission not found"},
	} {
		status, body := this.postAsAdminForDecommission(refused.path, refused.body)
		this.Equal(refused.status, status, refused.path+" "+refused.body)
		this.JSONEq(`{"message":"`+refused.message+`"}`, body, refused.path+" "+refused.body)
	}
	this.Equal(1, this.countRows("decommissions"))
	this.Equal(1, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestDecommissionApi_OnlyTheSignedInAdmin() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging")
	status, response := this.postAsAdminForDecommission("/api/create-api-key", `{"name":"admin-ci","permission":"write"}`)
	this.Require().Equal(http.StatusOK, status, response)
	var created struct {
		Key string `json:"key"`
	}
	this.Require().NoError(json.Unmarshal([]byte(response), &created))

	this.createActiveUser(decommissionReaderEmail, model.PermissionRead, decommissionReaderPassword)
	readerToken := this.signInToApi(decommissionReaderEmail, decommissionReaderPassword)

	for caller, token := range map[string]string{"reader": readerToken, "writer": this.writerToken, "the admin's API key": created.Key} {
		status, _, body := this.getWithToken("/api/show-participant-decommission?participant=petstore_api&environmentId=1", token)
		this.Equal(http.StatusForbidden, status, caller)
		this.JSONEq(`{"message":"forbidden"}`, body, caller)
		for path, request := range map[string]string{
			"/api/decommission-participant": `{"participant":"petstore_api","environmentId":1}`,
			"/api/reactivate-participant":   `{"participant":"petstore_api","decommissionId":1}`,
		} {
			status, _, body := this.postWithToken(path, token, request)
			this.Equal(http.StatusForbidden, status, caller+" "+path)
			this.JSONEq(`{"message":"forbidden"}`, body, caller+" "+path)
		}
	}
	this.Equal(0, this.countRows("decommissions"))
	this.Equal(1, this.countRows("current_deployments"))
}

func (this *IntegrationSuite) getForDecommission(path string, answer any) (body string) {
	status, body := this.get(path)
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), answer))

	return body
}

func (this *IntegrationSuite) TestDecommission_TheParticipantOverviewAnswersItsDecommissions() {
	this.setUpDecommission()
	this.deployForDecommission("petstore_api", "1.0.0", "staging", "production")
	this.decommission("petstore_api", 2)
	this.decommission("petstore_api", 1)
	type overview struct {
		Participant struct {
			Decommissioned bool `json:"decommissioned"`
		} `json:"participant"`
		States []struct {
			State           string `json:"state"`
			CanDecommission bool   `json:"canDecommission"`
		} `json:"states"`
		Decommissions json.RawMessage `json:"decommissions"`
	}
	read := func() (answer overview) {
		this.getForDecommission("/api/show-participant-overview?name=petstore_api", &answer)
		answer.Decommissions = decommissionTimes.ReplaceAll(answer.Decommissions, []byte(`"<time>"`))

		return answer
	}

	answer := read()
	this.True(answer.Participant.Decommissioned)
	this.JSONEq(`[
		{"id":2,"environment":{"id":1,"name":"staging"},"decommissionedAt":"<time>"},
		{"id":1,"environment":{"id":2,"name":"production"},"decommissionedAt":"<time>"}
	]`, string(answer.Decommissions), "in the order of the environments")

	this.reactivate("petstore_api", 2)
	answer = read()
	this.False(answer.Participant.Decommissioned)
	this.Equal("not-asked", answer.States[0].State, "reactivated, never checked")
	this.True(answer.States[0].CanDecommission, "a mistaken reactivation can be undone")
	this.Equal("decommissioned", answer.States[1].State)
	this.False(answer.States[1].CanDecommission)
	this.JSONEq(`[{"id":1,"environment":{"id":2,"name":"production"},"decommissionedAt":"<time>"}]`, string(answer.Decommissions))
}

func (this *IntegrationSuite) TestDecommission_TheStateWinsOverTheLatestCheckEverywhere() {
	this.setUpDecommission()
	this.publishForDecommission("petstore_api", "2.0.0", decommissionAPIWithoutPets)
	this.deployForDecommission("petstore_api", "1.0.0", "staging")
	this.deployForDecommission("petstore_web", "1.0.0", "staging")
	this.mustPostForDecommission("/api/can-i-deploy", decommissionTarget("petstore_api", "2.0.0", "staging"))
	this.mustPostForDecommission("/api/can-i-deploy", decommissionTarget("petstore_api", "2.0.0", "production"))
	type state struct {
		State           string `json:"state"`
		CanDecommission bool   `json:"canDecommission"`
	}
	var overview struct {
		Stuck   int   `json:"stuck"`
		Blocked []any `json:"blocked"`
	}
	this.getForDecommission("/api/show-overview", &overview)
	this.Require().Equal(1, overview.Stuck)

	this.decommission("petstore_api", 1)

	var participant struct {
		Participant struct {
			Decommissioned bool `json:"decommissioned"`
		} `json:"participant"`
		States        []state         `json:"states"`
		Decommissions json.RawMessage `json:"decommissions"`
	}
	this.getForDecommission("/api/show-participant-overview?name=petstore_api", &participant)
	this.True(participant.Participant.Decommissioned)
	this.Equal([]state{{"decommissioned", false}, {"decommissioned", false}}, participant.States, "production too: it is decommissioned everywhere")
	this.JSONEq(`[{"id":1,"environment":{"id":1,"name":"staging"},"decommissionedAt":"<time>"}]`,
		string(decommissionTimes.ReplaceAll(participant.Decommissions, []byte(`"<time>"`))))

	var version struct {
		Decommissioned bool    `json:"decommissioned"`
		States         []state `json:"states"`
	}
	this.getForDecommission("/api/show-contract-version?name=petstore_api&version=2.0.0", &version)
	this.True(version.Decommissioned)
	this.Equal([]state{{State: "decommissioned"}, {State: "decommissioned"}}, version.States)

	var compatibility struct {
		Counts map[string]int `json:"counts"`
		Rows   []struct {
			Participant string  `json:"participant"`
			Cells       []state `json:"cells"`
		} `json:"rows"`
	}
	this.getForDecommission("/api/show-compatibility?tab=all&name=petstore_api", &compatibility)
	this.Equal(map[string]int{"attention": 0, "blocked": 0, "ready": 0, "all": 1}, compatibility.Counts)
	this.Equal([]state{{State: "decommissioned"}, {State: "decommissioned"}}, compatibility.Rows[0].Cells)

	this.getForDecommission("/api/show-overview", &overview)
	this.Equal(0, overview.Stuck)
	this.Empty(overview.Blocked)

	for _, path := range []string{"show-participant-versions", "list-participant-deployments", "list-participant-checks"} {
		var tab struct {
			Participant struct {
				Decommissioned bool `json:"decommissioned"`
			} `json:"participant"`
		}
		this.getForDecommission("/api/"+path+"?name=petstore_api", &tab)
		this.True(tab.Participant.Decommissioned, path)
	}

	var listed struct {
		Participants []struct {
			Name           string `json:"name"`
			Decommissioned bool   `json:"decommissioned"`
		} `json:"participants"`
	}
	this.getForDecommission("/api/list-participant-pages", &listed)
	this.Require().Len(listed.Participants, 2)
	this.True(listed.Participants[0].Decommissioned)
	this.False(listed.Participants[1].Decommissioned)

	this.decommission("petstore_web", 1)
	this.execForDecommission(`DELETE FROM environments WHERE id = 1`)
	this.getForDecommission("/api/show-participant-overview?name=petstore_api", &participant)
	this.JSONEq(`[{"id":1,"environment":{"id":null,"name":"staging"},"decommissionedAt":"<time>"}]`,
		string(decommissionTimes.ReplaceAll(participant.Decommissions, []byte(`"<time>"`))))
	this.reactivate("petstore_api", 1)
	this.getForDecommission("/api/show-compatibility?tab=all&name=petstore_api", &compatibility)
	this.Equal([]state{{State: "ready"}}, compatibility.Rows[0].Cells, "its newest version shows by its last check again")
}
