package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/jackc/pgx/v5"
)

const (
	renameEnvironmentPath           = "/api/environments/rename"
	renameEnvironmentShowPath       = "/api/show-environment-rename"
	renameEnvironmentReaderEmail    = "rhea@x.com"
	renameEnvironmentReaderPassword = "rename-environment-correct-horse"
	renameEnvironmentBody           = `{"oldName":"production","newName":"prod"}`
	renameEnvironmentYAML           = `contract: bidirekt
provides:
  rest:
    /orders:
      get:
        responses:
          204: ~
`
)

type renameEnvironmentAnswer struct {
	status int
	body   string
}

func (this *IntegrationSuite) renameEnvironmentPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s %s: %s", path, body, response)
}

func (this *IntegrationSuite) renameEnvironmentAdminToken() string {
	return this.signInToApi(suiteAdminEmail, suiteAdminSecret)
}

func (this *IntegrationSuite) renameEnvironmentAsAdmin(body string) renameEnvironmentAnswer {
	status, _, response := this.postWithToken(renameEnvironmentPath, this.renameEnvironmentAdminToken(), body)

	return renameEnvironmentAnswer{status, response}
}

func (this *IntegrationSuite) renameEnvironmentCreate(names ...string) {
	for _, name := range names {
		this.renameEnvironmentPost("/api/environments", `{"environment":"`+name+`"}`)
	}
}

func (this *IntegrationSuite) renameEnvironmentPublish(participants ...string) {
	for _, participant := range participants {
		this.renameEnvironmentPost("/api/participants", `{"participant":"`+participant+`"}`)
		this.renameEnvironmentPost("/api/contracts", this.publishBody(participant, "v1", contractFragment{"api.yaml", renameEnvironmentYAML}))
	}
}

func (this *IntegrationSuite) renameEnvironmentDeploy(participant, environment string) renameEnvironmentAnswer {
	status, body := this.post("/api/deployments", `{"participant":"`+participant+`","version":"v1","environment":"`+environment+`"}`)

	return renameEnvironmentAnswer{status, body}
}

func (this *IntegrationSuite) renameEnvironmentDecommission(participant string, environmentID int64) {
	status, _, body := this.postWithToken("/api/decommission-participant", this.renameEnvironmentAdminToken(),
		fmt.Sprintf(`{"participant":%q,"environmentId":%d}`, participant, environmentID))
	this.Require().Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) renameEnvironmentNames() []string {
	return repository.NewEnvironmentRepository(this.Components.Databases).ListNames(context.Background())
}

func (this *IntegrationSuite) renameEnvironmentScan(query string, destinations ...any) {
	this.Require().NoError(this.Pool.QueryRow(context.Background(), query).Scan(destinations...))
}

// renameEnvironmentBlockWritesTo stops the transactions that come to write to the table, with what they already hold.
func (this *IntegrationSuite) renameEnvironmentBlockWritesTo(table string) pgx.Tx {
	ctx := context.Background()
	blocker, err := this.Pool.Begin(ctx)
	this.Require().NoError(err)
	_, err = blocker.Exec(ctx, `LOCK TABLE `+table+` IN SHARE MODE`)
	this.Require().NoError(err)

	return blocker
}

func (this *IntegrationSuite) renameEnvironmentAwaitLockWaiters(count int) {
	this.Require().Eventually(func() bool {
		var waiting int
		err := this.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`,
		).Scan(&waiting)

		return err == nil && waiting == count
	}, 10*time.Second, 10*time.Millisecond)
}

func renameEnvironmentInBackground(request func() renameEnvironmentAnswer) <-chan renameEnvironmentAnswer {
	answered := make(chan renameEnvironmentAnswer, 1)
	go func() { answered <- request() }()

	return answered
}

func (this *IntegrationSuite) TestRenameEnvironment_KeepsTheEnvironmentUnderTheNewNameAndStoresTheChange() {
	this.renameEnvironmentCreate("dev", "production", "staging")

	answer := this.renameEnvironmentAsAdmin(renameEnvironmentBody)

	this.Equal(renameEnvironmentAnswer{http.StatusOK, `{"message":"environment renamed"}`}, answer)
	this.Equal([]string{"dev", "prod", "staging"}, this.renameEnvironmentNames())
	var id int64
	this.renameEnvironmentScan(`SELECT id FROM environments WHERE name = 'prod'`, &id)
	this.Equal(int64(2), id)

	this.Require().Equal(1, this.countRows("registry_changes"))
	var kind, name, newName string
	var environmentID int64
	var participantID *int64
	var participantName *string
	var recent bool
	this.renameEnvironmentScan(`
		SELECT kind, environment_id, environment_name, new_name, participant_id, participant_name, created_at > now() - interval '1 minute'
		FROM registry_changes`, &kind, &environmentID, &name, &newName, &participantID, &participantName, &recent)
	this.Equal("environment_renamed", kind)
	this.Equal(int64(2), environmentID)
	this.Equal("production", name)
	this.Equal("prod", newName)
	this.Nil(participantID)
	this.Nil(participantName)
	this.True(recent)
}

func (this *IntegrationSuite) TestRenameEnvironment_RefusalsRenameNothing() {
	this.renameEnvironmentCreate("production", "staging")

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"malformed body":            {`{"oldName":`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"empty old name":            {`{"oldName":"","newName":"prod"}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"missing old name":          {`{"newName":"prod"}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"trailing space old name":   {`{"oldName":"production ","newName":"prod"}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"leading tab old name":      {`{"oldName":"\tproduction","newName":"prod"}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"empty new name":            {`{"oldName":"production","newName":""}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"missing new name":          {`{"oldName":"production"}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"leading space new name":    {`{"oldName":"production","newName":" prod"}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"trailing newline new name": {`{"oldName":"production","newName":"prod\n"}`, http.StatusBadRequest, `{"message":"environment invalid input"}`},
		"current name":              {`{"oldName":"production","newName":"production"}`, http.StatusBadRequest, `{"message":"new name is the current name"}`},
		"unknown environment":       {`{"oldName":"qa","newName":"prod"}`, http.StatusNotFound, `{"message":"environment not found"}`},
		"taken":                     {`{"oldName":"production","newName":"staging"}`, http.StatusConflict, `{"message":"environment already exists"}`},
	} {
		this.Run(name, func() {
			this.Equal(renameEnvironmentAnswer{refused.status, refused.response}, this.renameEnvironmentAsAdmin(refused.body))
		})
	}

	this.Equal([]string{"production", "staging"}, this.renameEnvironmentNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameEnvironment_WhileParticipantsRunThereItAnswersEachWithItsVersion() {
	this.renameEnvironmentCreate("production", "staging")
	this.renameEnvironmentPublish("pay", "orders", "web")
	for _, deployed := range [][2]string{{"pay", "production"}, {"orders", "production"}, {"web", "staging"}} {
		this.Require().Equal(http.StatusOK, this.renameEnvironmentDeploy(deployed[0], deployed[1]).status)
	}
	inUse := renameEnvironmentAnswer{
		http.StatusConflict,
		`{"message":"environment is in use","participants":[{"participant":"orders","version":"v1"},{"participant":"pay","version":"v1"}]}`,
	}

	this.Equal(inUse, this.renameEnvironmentAsAdmin(renameEnvironmentBody))
	this.Equal(inUse, this.renameEnvironmentAsAdmin(`{"oldName":"production","newName":"production"}`))
	this.Equal(inUse, this.renameEnvironmentAsAdmin(`{"oldName":"production","newName":"staging"}`))
	this.Equal([]string{"production", "staging"}, this.renameEnvironmentNames())
	this.Equal(0, this.countRows("registry_changes"))

	this.renameEnvironmentDecommission("pay", 1)
	this.renameEnvironmentDecommission("orders", 1)
	this.Equal(http.StatusOK, this.renameEnvironmentAsAdmin(renameEnvironmentBody).status)
	this.Equal([]string{"prod", "staging"}, this.renameEnvironmentNames())
}

func (this *IntegrationSuite) TestRenameEnvironment_EveryParticipantThatRunsThereIsListed() {
	const running = 60
	this.renameEnvironmentCreate("production")
	_, err := this.Pool.Exec(context.Background(), `
		WITH registered AS (
			INSERT INTO participants (name) SELECT 'p' || lpad(n::text, 2, '0') FROM generate_series(1, $1::int) n RETURNING id
		), contract AS (
			INSERT INTO contracts (participant_id, checksum) SELECT id, decode(md5(id::text), 'hex') FROM registered RETURNING id, participant_id
		)
		INSERT INTO current_deployments (participant_id, environment_id, version, contract_id, deployed_at)
		SELECT participant_id, 1, 'v1', id, now() FROM contract`, running)
	this.Require().NoError(err)

	answer := this.renameEnvironmentAsAdmin(renameEnvironmentBody)

	this.Equal(http.StatusConflict, answer.status)
	var body struct {
		Participants []struct{ Participant, Version string } `json:"participants"`
	}
	this.Require().NoError(json.Unmarshal([]byte(answer.body), &body))
	this.Require().Len(body.Participants, running)
	this.Equal("p01", body.Participants[0].Participant)
	this.Equal("p60", body.Participants[running-1].Participant)
}

func (this *IntegrationSuite) TestRenameEnvironment_TheHistoryKeepsTheNameOfTheDayAndTheDecommissionFollows() {
	this.renameEnvironmentCreate("production")
	this.renameEnvironmentPublish("orders")
	this.renameEnvironmentPost("/api/can-i-deploy", `{"participant":"orders","version":"v1","environment":"production"}`)
	this.Require().Equal(http.StatusOK, this.renameEnvironmentDeploy("orders", "production").status)
	this.renameEnvironmentDecommission("orders", 1)

	this.Require().Equal(http.StatusOK, this.renameEnvironmentAsAdmin(renameEnvironmentBody).status)

	for _, table := range []string{"deployments", "compatibility_checks"} {
		var id int64
		var name string
		this.renameEnvironmentScan(`SELECT environment_id, environment_name FROM `+table, &id, &name)
		this.Equal(int64(1), id, table)
		this.Equal("production", name, table)
	}
	var decommissionedIn, changedIn string
	this.renameEnvironmentScan(`SELECT environment_name FROM decommissions`, &decommissionedIn)
	this.renameEnvironmentScan(`SELECT environment_name FROM registry_changes WHERE kind = 'participant_decommissioned'`, &changedIn)
	this.Equal("prod", decommissionedIn)
	this.Equal("production", changedIn)

	this.Equal(renameEnvironmentAnswer{http.StatusConflict, `{"message":"orders is decommissioned"}`}, this.renameEnvironmentDeploy("orders", "prod"))
	status, _, body := this.postWithToken("/api/reactivate-participant", this.renameEnvironmentAdminToken(), `{"participant":"orders","decommissionId":1}`)
	this.Require().Equal(http.StatusOK, status, body)

	this.Equal(renameEnvironmentAnswer{http.StatusNotFound, `{"message":"environment not found"}`}, this.renameEnvironmentDeploy("orders", "production"))
	this.renameEnvironmentPost("/api/can-i-deploy", `{"participant":"orders","version":"v1","environment":"prod"}`)
	this.Require().Equal(http.StatusOK, this.renameEnvironmentDeploy("orders", "prod").status)
	for _, table := range []string{"deployments", "compatibility_checks"} {
		var name string
		this.renameEnvironmentScan(`SELECT environment_name FROM `+table+` ORDER BY id DESC LIMIT 1`, &name)
		this.Equal("prod", name, table)
	}
}

func (this *IntegrationSuite) TestRenameEnvironment_OnlyTheSignedInAdminMayAsk() {
	this.renameEnvironmentCreate("production")
	this.createActiveUser(renameEnvironmentReaderEmail, model.PermissionRead, renameEnvironmentReaderPassword)
	credentials := map[string]string{
		"a writer": this.writerToken,
		"a reader": this.signInToApi(renameEnvironmentReaderEmail, renameEnvironmentReaderPassword),
	}
	adminToken := this.renameEnvironmentAdminToken()
	for _, permission := range []string{"read", "write"} {
		status, _, body := this.postWithToken("/api/create-api-key", adminToken, `{"name":"`+permission+`-ci","permission":"`+permission+`"}`)
		this.Require().Equal(http.StatusOK, status, body)
		var created struct {
			Key string `json:"key"`
		}
		this.Require().NoError(json.Unmarshal([]byte(body), &created))
		credentials["the admin's "+permission+" API key"] = created.Key
	}

	for name, credential := range credentials {
		this.Run(name, func() {
			for _, body := range []string{renameEnvironmentBody, `{"oldName":`} {
				status, _, response := this.postWithToken(renameEnvironmentPath, credential, body)
				this.Equal(http.StatusForbidden, status)
				this.JSONEq(`{"message":"forbidden"}`, response)
			}

			for _, query := range []string{"?id=1", ""} {
				status, _, response := this.getWithToken(renameEnvironmentShowPath+query, credential)
				this.Equal(http.StatusForbidden, status)
				this.JSONEq(`{"message":"forbidden"}`, response)
			}
		})
	}

	status, _, _ := this.postWithToken(renameEnvironmentPath, "", renameEnvironmentBody)
	this.Equal(http.StatusUnauthorized, status)
	status, _, _ = this.getWithToken(renameEnvironmentShowPath+"?id=1", "")
	this.Equal(http.StatusUnauthorized, status)
	this.Equal([]string{"production"}, this.renameEnvironmentNames())
}

func (this *IntegrationSuite) TestShowEnvironmentRename_AnswersWhatRunsThere() {
	this.renameEnvironmentCreate("production", "staging")
	this.renameEnvironmentPublish("orders")
	this.Require().Equal(http.StatusOK, this.renameEnvironmentDeploy("orders", "production").status)
	token := this.renameEnvironmentAdminToken()

	for query, expected := range map[string]renameEnvironmentAnswer{
		"?id=1": {http.StatusOK, `{"message":"environment rename","environment":{"id":1,"name":"production"},"participants":[{"participant":"orders","version":"v1"}]}`},
		"?id=2": {http.StatusOK, `{"message":"environment rename","environment":{"id":2,"name":"staging"},"participants":[]}`},
		"?id=9": {http.StatusNotFound, `{"message":"environment not found"}`},
		"?id=0": {http.StatusBadRequest, `{"message":"invalid id"}`},
		"?id=x": {http.StatusBadRequest, `{"message":"invalid id"}`},
		"":      {http.StatusBadRequest, `{"message":"invalid id"}`},
	} {
		this.Run(query, func() {
			status, _, body := this.getWithToken(renameEnvironmentShowPath+query, token)
			this.Equal(expected, renameEnvironmentAnswer{status, body})
		})
	}
}

func (this *IntegrationSuite) TestRenameEnvironment_WithoutItsChangeStoredNothingIsRenamed() {
	ctx := context.Background()
	this.renameEnvironmentCreate("production")
	_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes ADD CONSTRAINT refuse_every_change CHECK (false)`)
	this.Require().NoError(err)
	defer func() {
		_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes DROP CONSTRAINT refuse_every_change`)
		this.Require().NoError(err)
	}()

	this.Equal(http.StatusInternalServerError, this.renameEnvironmentAsAdmin(renameEnvironmentBody).status)

	this.Equal([]string{"production"}, this.renameEnvironmentNames())
}

func (this *IntegrationSuite) TestRenameEnvironment_WaitsForADeploymentThatCommitsFirstAndIsRefused() {
	ctx := context.Background()
	this.renameEnvironmentCreate("production")
	this.renameEnvironmentPublish("orders")
	blocker := this.renameEnvironmentBlockWritesTo("deployments")
	defer func() { _ = blocker.Rollback(ctx) }()

	deployed := renameEnvironmentInBackground(func() renameEnvironmentAnswer { return this.renameEnvironmentDeploy("orders", "production") })
	this.renameEnvironmentAwaitLockWaiters(1)
	renamed := renameEnvironmentInBackground(func() renameEnvironmentAnswer { return this.renameEnvironmentAsAdmin(renameEnvironmentBody) })
	this.renameEnvironmentAwaitLockWaiters(2)
	this.Require().NoError(blocker.Rollback(ctx))

	this.Equal(renameEnvironmentAnswer{http.StatusOK, `{"message":"deployment recorded"}`}, <-deployed)
	this.Equal(renameEnvironmentAnswer{
		http.StatusConflict,
		`{"message":"environment is in use","participants":[{"participant":"orders","version":"v1"}]}`,
	}, <-renamed)
	this.Equal([]string{"production"}, this.renameEnvironmentNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameEnvironment_ADeploymentThatWaitedForTheRenameFindsNoEnvironmentAndStoresNothing() {
	ctx := context.Background()
	this.renameEnvironmentCreate("production")
	this.renameEnvironmentPublish("orders")
	blocker := this.renameEnvironmentBlockWritesTo("registry_changes")
	defer func() { _ = blocker.Rollback(ctx) }()

	renamed := renameEnvironmentInBackground(func() renameEnvironmentAnswer { return this.renameEnvironmentAsAdmin(renameEnvironmentBody) })
	this.renameEnvironmentAwaitLockWaiters(1)
	deployed := renameEnvironmentInBackground(func() renameEnvironmentAnswer { return this.renameEnvironmentDeploy("orders", "production") })
	this.renameEnvironmentAwaitLockWaiters(2)
	this.Require().NoError(blocker.Rollback(ctx))

	this.Equal(renameEnvironmentAnswer{http.StatusOK, `{"message":"environment renamed"}`}, <-renamed)
	this.Equal(renameEnvironmentAnswer{http.StatusNotFound, `{"message":"environment not found"}`}, <-deployed)
	this.Equal([]string{"prod"}, this.renameEnvironmentNames())
	this.Equal(0, this.countRows("deployments"))
	this.Equal(0, this.countRows("current_deployments"))
}

func (this *IntegrationSuite) TestRenameEnvironment_WaitsForAReactivationThereAndBothSucceed() {
	ctx := context.Background()
	this.renameEnvironmentCreate("production")
	this.renameEnvironmentPublish("orders")
	this.Require().Equal(http.StatusOK, this.renameEnvironmentDeploy("orders", "production").status)
	this.renameEnvironmentDecommission("orders", 1)
	token := this.renameEnvironmentAdminToken()
	blocker := this.renameEnvironmentBlockWritesTo("registry_changes")
	defer func() { _ = blocker.Rollback(ctx) }()

	reactivated := renameEnvironmentInBackground(func() renameEnvironmentAnswer {
		status, _, body := this.postWithToken("/api/reactivate-participant", token, `{"participant":"orders","decommissionId":1}`)
		return renameEnvironmentAnswer{status, body}
	})
	this.renameEnvironmentAwaitLockWaiters(1)
	renamed := renameEnvironmentInBackground(func() renameEnvironmentAnswer { return this.renameEnvironmentAsAdmin(renameEnvironmentBody) })
	this.renameEnvironmentAwaitLockWaiters(2)
	this.Require().NoError(blocker.Rollback(ctx))

	this.Equal(renameEnvironmentAnswer{http.StatusOK, `{"message":"participant reactivated"}`}, <-reactivated)
	this.Equal(renameEnvironmentAnswer{http.StatusOK, `{"message":"environment renamed"}`}, <-renamed)
	this.Equal([]string{"prod"}, this.renameEnvironmentNames())
	this.Equal(0, this.countRows("decommissions"))
}

func (this *IntegrationSuite) TestRenameEnvironment_TheAnswersAreCheckedAgainUnderTheLock() {
	ctx := context.Background()
	this.renameEnvironmentCreate("production", "staging")
	this.renameEnvironmentPublish("orders")
	environments := repository.NewEnvironmentRepository(this.Components.Databases)
	read, found := environments.FindByName(ctx, "production")
	this.Require().True(found)

	this.Equal(repository.RenameEnvironmentNameTaken, environments.Rename(ctx, read, "staging"))
	this.Require().Equal(http.StatusOK, this.renameEnvironmentDeploy("orders", "production").status)
	this.Equal(repository.RenameEnvironmentInUse, environments.Rename(ctx, read, "prod"))
	this.renameEnvironmentDecommission("orders", 1)
	this.Equal(repository.EnvironmentRenamed, environments.Rename(ctx, read, "prod"))
	this.Equal(repository.RenameEnvironmentNotFound, environments.Rename(ctx, read, "live"))
	this.Equal(repository.RenameEnvironmentNotFound, environments.Rename(ctx, &model.Environment{ID: 9, Name: "production"}, "live"))

	this.Equal([]string{"prod", "staging"}, this.renameEnvironmentNames())
}
