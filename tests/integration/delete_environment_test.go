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
	deleteEnvironmentPath           = "/api/delete-environment"
	deleteEnvironmentShowPath       = "/api/show-environment-deletion"
	deleteEnvironmentReaderEmail    = "dora@x.com"
	deleteEnvironmentReaderPassword = "delete-environment-correct-horse"
	deleteEnvironmentYAML           = `contract: bidirekt
provides:
  rest:
    /orders:
      get:
        responses:
          204: ~
`
)

type deleteEnvironmentAnswer struct {
	status int
	body   string
}

func (this *IntegrationSuite) deleteEnvironmentPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s %s: %s", path, body, response)
}

func (this *IntegrationSuite) deleteEnvironmentAdminToken() string {
	return this.signInToApi(suiteAdminEmail, suiteAdminSecret)
}

func (this *IntegrationSuite) deleteEnvironmentAsAdmin(body string) deleteEnvironmentAnswer {
	status, _, response := this.postWithToken(deleteEnvironmentPath, this.deleteEnvironmentAdminToken(), body)

	return deleteEnvironmentAnswer{status, response}
}

func (this *IntegrationSuite) deleteEnvironmentCreate(names ...string) {
	for _, name := range names {
		this.deleteEnvironmentPost("/api/environments", `{"environment":"`+name+`"}`)
	}
}

func (this *IntegrationSuite) deleteEnvironmentPublish(participants ...string) {
	for _, participant := range participants {
		this.deleteEnvironmentPost("/api/participants", `{"participant":"`+participant+`"}`)
		this.deleteEnvironmentPost("/api/contracts", this.publishBody(participant, "v1", contractFragment{"api.yaml", deleteEnvironmentYAML}))
	}
}

func (this *IntegrationSuite) deleteEnvironmentAsk(path, participant, environment string) deleteEnvironmentAnswer {
	status, body := this.post(path, `{"participant":"`+participant+`","version":"v1","environment":"`+environment+`"}`)

	return deleteEnvironmentAnswer{status, body}
}

func (this *IntegrationSuite) deleteEnvironmentDeploy(participant, environment string) {
	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsk("/api/deployments", participant, environment).status)
}

func (this *IntegrationSuite) deleteEnvironmentDecommission(participant string, environmentID int64) {
	status, _, body := this.postWithToken("/api/decommission-participant", this.deleteEnvironmentAdminToken(),
		fmt.Sprintf(`{"participant":%q,"environmentId":%d}`, participant, environmentID))
	this.Require().Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) deleteEnvironmentNames() []string {
	return repository.NewEnvironmentRepository(this.Components.Databases).ListNames(context.Background())
}

func (this *IntegrationSuite) deleteEnvironmentScan(query string, destinations ...any) {
	this.Require().NoError(this.Pool.QueryRow(context.Background(), query).Scan(destinations...))
}

// deleteEnvironmentBlockWritesTo stops the transactions that come to write to the table, with what they already hold.
func (this *IntegrationSuite) deleteEnvironmentBlockWritesTo(table string) pgx.Tx {
	ctx := context.Background()
	blocker, err := this.Pool.Begin(ctx)
	this.Require().NoError(err)
	_, err = blocker.Exec(ctx, `LOCK TABLE `+table+` IN SHARE MODE`)
	this.Require().NoError(err)

	return blocker
}

func (this *IntegrationSuite) deleteEnvironmentAwaitLockWaiters(count int) {
	this.Require().Eventually(func() bool {
		var waiting int
		err := this.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`,
		).Scan(&waiting)

		return err == nil && waiting == count
	}, 10*time.Second, 10*time.Millisecond)
}

// deleteEnvironmentInOrder starts the second request once the first holds its locks, and answers both.
func (this *IntegrationSuite) deleteEnvironmentInOrder(blockedTable string, first, second func() deleteEnvironmentAnswer) (firstAnswer, secondAnswer deleteEnvironmentAnswer) {
	ctx := context.Background()
	blocker := this.deleteEnvironmentBlockWritesTo(blockedTable)
	defer func() { _ = blocker.Rollback(ctx) }()

	answers := make([]chan deleteEnvironmentAnswer, 0, 2)
	for _, request := range []func() deleteEnvironmentAnswer{first, second} {
		answered := make(chan deleteEnvironmentAnswer, 1)
		answers = append(answers, answered)
		go func() { answered <- request() }()
		this.deleteEnvironmentAwaitLockWaiters(len(answers))
	}
	this.Require().NoError(blocker.Rollback(ctx))

	return <-answers[0], <-answers[1]
}

func (this *IntegrationSuite) TestDeleteEnvironment_TheHistoryStaysWithItsNameAndTheDeletionJoinsIt() {
	this.deleteEnvironmentCreate("qa", "production")
	this.deleteEnvironmentPublish("orders")
	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsk("/api/can-i-deploy", "orders", "qa").status)
	this.deleteEnvironmentDeploy("orders", "qa")
	this.deleteEnvironmentDecommission("orders", 1)

	this.Equal(deleteEnvironmentAnswer{http.StatusOK, `{"message":"environment deleted"}`}, this.deleteEnvironmentAsAdmin(`{"id":1}`))

	this.Equal([]string{"production"}, this.deleteEnvironmentNames())
	for _, table := range []string{"deployments", "compatibility_checks", "decommissions", "registry_changes WHERE kind = 'participant_decommissioned'"} {
		var id *int64
		var name string
		this.deleteEnvironmentScan(`SELECT environment_id, environment_name FROM `+table, &id, &name)
		this.Nil(id, table)
		this.Equal("qa", name, table)
	}
	var environmentID, participantID *int64
	var name string
	var participantName, newName *string
	var recent bool
	this.deleteEnvironmentScan(`
		SELECT environment_id, environment_name, participant_id, participant_name, new_name, created_at > now() - interval '1 minute'
		FROM registry_changes WHERE kind = 'environment_deleted'`, &environmentID, &name, &participantID, &participantName, &newName, &recent)
	this.Nil(environmentID)
	this.Equal("qa", name)
	this.Nil(participantID)
	this.Nil(participantName)
	this.Nil(newName)
	this.True(recent)
}

func (this *IntegrationSuite) TestDeleteEnvironment_IsGoneFromEveryListAndNotFoundByThePipelines() {
	this.deleteEnvironmentCreate("qa", "production")
	this.deleteEnvironmentPublish("orders")
	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsk("/api/can-i-deploy", "orders", "qa").status)

	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsAdmin(`{"id":1}`).status)

	status, body := this.get("/api/environments")
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environments listed successfully","environments":["production"]}`, body)
	for _, path := range []string{"/api/list-environment-pages", "/api/show-compatibility", "/api/show-overview", "/api/show-participant-overview?name=orders"} {
		status, body = this.get(path)
		this.Equal(http.StatusOK, status, path)
		this.Contains(body, `"name":"production"`, path)
		this.NotContains(body, `"name":"qa"`, path)
	}
	status, body = this.get("/api/list-activity?type=deployments")
	this.Equal(http.StatusOK, status)
	this.Contains(body, `"environments":[{"id":2,"name":"production"}]`)
	status, _ = this.get("/api/show-environment?id=1")
	this.Equal(http.StatusNotFound, status)

	notFound := deleteEnvironmentAnswer{http.StatusNotFound, `{"message":"environment not found"}`}
	this.Equal(notFound, this.deleteEnvironmentAsk("/api/can-i-deploy", "orders", "qa"))
	this.Equal(notFound, this.deleteEnvironmentAsk("/api/deployments", "orders", "qa"))
	this.Equal(notFound, this.deleteEnvironmentAsAdmin(`{"id":1}`))
	this.Equal(1, this.countRows("compatibility_checks"))
	this.Equal(0, this.countRows("deployments"))
}

func (this *IntegrationSuite) TestDeleteEnvironment_TheOthersKeepTheirOrderAndAreStillMovedAndCreatedAroundTheGap() {
	this.deleteEnvironmentCreate("dev", "qa", "staging", "production")

	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsAdmin(`{"id":2}`).status)
	this.Equal([]string{"dev", "staging", "production"}, this.deleteEnvironmentNames())

	this.deleteEnvironmentPost("/api/move-environment", `{"id":3,"direction":"up"}`)
	this.Equal([]string{"staging", "dev", "production"}, this.deleteEnvironmentNames())
	this.deleteEnvironmentPost("/api/move-environment", `{"id":3,"direction":"down"}`)
	this.Equal([]string{"dev", "staging", "production"}, this.deleteEnvironmentNames())

	this.deleteEnvironmentPost("/api/environments", `{"environment":"qa","after":"dev"}`)
	this.Equal([]string{"dev", "qa", "staging", "production"}, this.deleteEnvironmentNames())

	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsAdmin(`{"id":4}`).status)
	this.deleteEnvironmentCreate("live")
	this.Equal([]string{"dev", "qa", "staging", "live"}, this.deleteEnvironmentNames())
}

func (this *IntegrationSuite) TestDeleteEnvironment_TheLastOneIsDeletedAndItsNameIsFree() {
	this.deleteEnvironmentCreate("production")

	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsAdmin(`{"id":1}`).status)
	this.Empty(this.deleteEnvironmentNames())

	this.deleteEnvironmentCreate("production")
	this.Equal([]string{"production"}, this.deleteEnvironmentNames())
}

func (this *IntegrationSuite) TestDeleteEnvironment_WhileParticipantsRunThereItAnswersEachWithItsVersion() {
	this.deleteEnvironmentCreate("production", "staging")
	this.deleteEnvironmentPublish("pay", "orders", "web")
	this.deleteEnvironmentDeploy("pay", "production")
	this.deleteEnvironmentDeploy("orders", "production")
	this.deleteEnvironmentDeploy("web", "staging")

	this.Equal(deleteEnvironmentAnswer{
		http.StatusConflict,
		`{"message":"environment is in use","participants":[{"participant":"orders","version":"v1"},{"participant":"pay","version":"v1"}]}`,
	}, this.deleteEnvironmentAsAdmin(`{"id":1}`))
	this.Equal([]string{"production", "staging"}, this.deleteEnvironmentNames())
	this.Equal(0, this.countRows("registry_changes"))

	this.deleteEnvironmentDecommission("pay", 1)
	this.deleteEnvironmentDecommission("orders", 1)
	this.Equal(http.StatusOK, this.deleteEnvironmentAsAdmin(`{"id":1}`).status)
	this.Equal([]string{"staging"}, this.deleteEnvironmentNames())
}

func (this *IntegrationSuite) TestDeleteEnvironment_RefusesAnInvalidOrUnknownID() {
	this.deleteEnvironmentCreate("production")
	invalid := deleteEnvironmentAnswer{http.StatusBadRequest, `{"message":"delete environment invalid input"}`}

	for body, expected := range map[string]deleteEnvironmentAnswer{
		`{"id":`:                {http.StatusBadRequest, invalid.body},
		`{}`:                    invalid,
		`{"id":0}`:              invalid,
		`{"id":-1}`:             invalid,
		`{"id":"1"}`:            invalid,
		`{"name":"production"}`: invalid,
		`{"id":9}`:              {http.StatusNotFound, `{"message":"environment not found"}`},
	} {
		this.Run(body, func() {
			this.Equal(expected, this.deleteEnvironmentAsAdmin(body))
		})
	}

	this.Equal([]string{"production"}, this.deleteEnvironmentNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestShowEnvironmentDeletion_AnswersWhatStaysAndWhatRunsThere() {
	this.deleteEnvironmentCreate("production", "staging")
	this.deleteEnvironmentPublish("orders")
	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsk("/api/can-i-deploy", "orders", "production").status)
	this.Require().Equal(http.StatusOK, this.deleteEnvironmentAsk("/api/can-i-deploy", "orders", "production").status)
	this.deleteEnvironmentDeploy("orders", "production")
	token := this.deleteEnvironmentAdminToken()

	for query, expected := range map[string]deleteEnvironmentAnswer{
		"?id=1": {http.StatusOK, `{"message":"environment deletion","environment":{"id":1,"name":"production"},"deployments":1,"checks":2,"participants":[{"participant":"orders","version":"v1"}]}`},
		"?id=2": {http.StatusOK, `{"message":"environment deletion","environment":{"id":2,"name":"staging"},"deployments":0,"checks":0,"participants":[]}`},
		"?id=9": {http.StatusNotFound, `{"message":"environment not found"}`},
		"?id=0": {http.StatusBadRequest, `{"message":"invalid id"}`},
		"?id=x": {http.StatusBadRequest, `{"message":"invalid id"}`},
		"":      {http.StatusBadRequest, `{"message":"invalid id"}`},
	} {
		this.Run(query, func() {
			status, _, body := this.getWithToken(deleteEnvironmentShowPath+query, token)
			this.Equal(expected, deleteEnvironmentAnswer{status, body})
		})
	}
	this.Equal([]string{"production", "staging"}, this.deleteEnvironmentNames())
}

func (this *IntegrationSuite) TestDeleteEnvironment_OnlyTheSignedInAdminMayAsk() {
	this.deleteEnvironmentCreate("production")
	this.createActiveUser(deleteEnvironmentReaderEmail, model.PermissionRead, deleteEnvironmentReaderPassword)
	credentials := map[string]string{
		"a writer": this.writerToken,
		"a reader": this.signInToApi(deleteEnvironmentReaderEmail, deleteEnvironmentReaderPassword),
	}
	adminToken := this.deleteEnvironmentAdminToken()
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
			for _, body := range []string{`{"id":1}`, `{"id":`} {
				status, _, response := this.postWithToken(deleteEnvironmentPath, credential, body)
				this.Equal(http.StatusForbidden, status)
				this.JSONEq(`{"message":"forbidden"}`, response)
			}

			for _, query := range []string{"?id=1", ""} {
				status, _, response := this.getWithToken(deleteEnvironmentShowPath+query, credential)
				this.Equal(http.StatusForbidden, status)
				this.JSONEq(`{"message":"forbidden"}`, response)
			}
		})
	}

	this.Equal([]string{"production"}, this.deleteEnvironmentNames())
}

func (this *IntegrationSuite) TestDeleteEnvironment_WithoutItsChangeStoredNothingIsDeleted() {
	ctx := context.Background()
	this.deleteEnvironmentCreate("production")
	_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes ADD CONSTRAINT refuse_every_change CHECK (false)`)
	this.Require().NoError(err)
	defer func() {
		_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes DROP CONSTRAINT refuse_every_change`)
		this.Require().NoError(err)
	}()

	this.Equal(http.StatusInternalServerError, this.deleteEnvironmentAsAdmin(`{"id":1}`).status)

	this.Equal([]string{"production"}, this.deleteEnvironmentNames())
}

func (this *IntegrationSuite) TestDeleteEnvironment_WaitsForADeploymentThatCommitsFirstAndIsRefused() {
	this.deleteEnvironmentCreate("production")
	this.deleteEnvironmentPublish("orders")

	deployed, deleted := this.deleteEnvironmentInOrder("deployments",
		func() deleteEnvironmentAnswer {
			return this.deleteEnvironmentAsk("/api/deployments", "orders", "production")
		},
		func() deleteEnvironmentAnswer { return this.deleteEnvironmentAsAdmin(`{"id":1}`) },
	)

	this.Equal(deleteEnvironmentAnswer{http.StatusOK, `{"message":"deployment recorded"}`}, deployed)
	this.Equal(deleteEnvironmentAnswer{
		http.StatusConflict,
		`{"message":"environment is in use","participants":[{"participant":"orders","version":"v1"}]}`,
	}, deleted)
	this.Equal([]string{"production"}, this.deleteEnvironmentNames())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestDeleteEnvironment_WhatWaitedForTheDeletionFindsNoEnvironmentAndStoresNothing() {
	for _, path := range []string{"/api/deployments", "/api/can-i-deploy"} {
		this.Run(path, func() {
			this.SetupTest()
			this.deleteEnvironmentCreate("production")
			this.deleteEnvironmentPublish("orders")

			deleted, asked := this.deleteEnvironmentInOrder("registry_changes",
				func() deleteEnvironmentAnswer { return this.deleteEnvironmentAsAdmin(`{"id":1}`) },
				func() deleteEnvironmentAnswer { return this.deleteEnvironmentAsk(path, "orders", "production") },
			)

			this.Equal(deleteEnvironmentAnswer{http.StatusOK, `{"message":"environment deleted"}`}, deleted)
			this.Equal(deleteEnvironmentAnswer{http.StatusNotFound, `{"message":"environment not found"}`}, asked)
			this.Empty(this.deleteEnvironmentNames())
			for _, table := range []string{"deployments", "current_deployments", "compatibility_checks", "compatibility_check_results", "compatibility_verdicts"} {
				this.Equal(0, this.countRows(table), table)
			}
		})
	}
}

func (this *IntegrationSuite) TestDeleteEnvironment_ACheckThatCommitsFirstStaysInTheHistory() {
	this.deleteEnvironmentCreate("production")
	this.deleteEnvironmentPublish("orders")

	checked, deleted := this.deleteEnvironmentInOrder("compatibility_checks",
		func() deleteEnvironmentAnswer {
			return this.deleteEnvironmentAsk("/api/can-i-deploy", "orders", "production")
		},
		func() deleteEnvironmentAnswer { return this.deleteEnvironmentAsAdmin(`{"id":1}`) },
	)

	this.Equal(http.StatusOK, checked.status, checked.body)
	this.Equal(http.StatusOK, deleted.status, deleted.body)
	var id *int64
	var name string
	this.deleteEnvironmentScan(`SELECT environment_id, environment_name FROM compatibility_checks`, &id, &name)
	this.Nil(id)
	this.Equal("production", name)
}

func (this *IntegrationSuite) TestCanIDeploy_ACheckThatWaitedForARenameIsNotStoredUnderTheOldName() {
	this.deleteEnvironmentCreate("production")
	this.deleteEnvironmentPublish("orders")

	renamed, checked := this.deleteEnvironmentInOrder("registry_changes",
		func() deleteEnvironmentAnswer {
			status, _, body := this.postWithToken("/api/environments/rename", this.deleteEnvironmentAdminToken(), `{"oldName":"production","newName":"live"}`)
			return deleteEnvironmentAnswer{status, body}
		},
		func() deleteEnvironmentAnswer {
			return this.deleteEnvironmentAsk("/api/can-i-deploy", "orders", "production")
		},
	)

	this.Equal(http.StatusOK, renamed.status, renamed.body)
	this.Equal(deleteEnvironmentAnswer{http.StatusNotFound, `{"message":"environment not found"}`}, checked)
	this.Equal(0, this.countRows("compatibility_checks"))
}

func (this *IntegrationSuite) TestDeleteEnvironment_TheAnswersAreCheckedAgainUnderTheLock() {
	ctx := context.Background()
	this.deleteEnvironmentCreate("production")
	this.deleteEnvironmentPublish("orders")
	environments := repository.NewEnvironmentRepository(this.Components.Databases)

	this.deleteEnvironmentDeploy("orders", "production")
	this.Equal(repository.DeleteEnvironmentInUse, environments.Delete(ctx, 1))
	this.Equal([]string{"production"}, this.deleteEnvironmentNames())
	this.deleteEnvironmentDecommission("orders", 1)
	this.Equal(repository.EnvironmentDeleted, environments.Delete(ctx, 1))
	this.Equal(repository.DeleteEnvironmentNotFound, environments.Delete(ctx, 1))
}
