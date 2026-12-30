package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/bidirekt/bidirekt/internal/repository"
)

const (
	renameParticipantPath = "/api/rename-participant"
	renameParticipantBody = `{"participant":"pay","newName":"payments"}`

	renameParticipantContract = `contract: bidirekt
provides:
  rest:
    /pay:
      get:
        responses:
          200: ~
`
	renameParticipantGraph = `contract: bidirekt
provides:
  graphql:
    graph: petstore_graph
`
	renameParticipantSubgraph = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key"])

type Query {
  pet(id: ID!): Pet
}

type Pet @key(fields: "id") {
  id: ID!
}
`
)

type renameParticipantAnswer struct {
	status int
	body   string
}

func (this *IntegrationSuite) createForRenameParticipant(names ...string) {
	for _, name := range names {
		status, body := this.post("/api/participants", `{"participant":"`+name+`"}`)
		this.Require().Equal(http.StatusOK, status, body)
	}
}

func (this *IntegrationSuite) publishForRenameParticipant(participant string) renameParticipantAnswer {
	status, body := this.post("/api/contracts", this.publishBody(participant, "1.0.0", contractFragment{"contract.yaml", renameParticipantContract}))

	return renameParticipantAnswer{status, body}
}

func (this *IntegrationSuite) renameParticipantAdminToken() string {
	return this.signInToApi(suiteAdminEmail, suiteAdminSecret)
}

func (this *IntegrationSuite) namesForRenameParticipant() []string {
	return repository.NewParticipantRepository(this.Components.Databases).ListNames(context.Background())
}

// One request at a time is sent while a transaction of the test holds the participant, so whoever waits is that request.
func (this *IntegrationSuite) waitForTheParticipantLock() {
	this.Require().Eventually(func() bool {
		var waiting int
		err := this.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`,
		).Scan(&waiting)

		return err == nil && waiting == 1
	}, 10*time.Second, 10*time.Millisecond)
}

func (this *IntegrationSuite) TestRenameParticipant_KeepsTheParticipantUnderTheNewNameAndStoresTheChange() {
	this.createForRenameParticipant("pay")
	ctx := context.Background()

	status, _, body := this.postWithToken(renameParticipantPath, this.renameParticipantAdminToken(), renameParticipantBody)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"participant renamed"}`, body)
	this.Equal([]string{"payments"}, this.namesForRenameParticipant())
	var id, participantID int64
	var kind, name, newName string
	var environmentID *int64
	var environmentName *string
	var recent bool
	this.Require().NoError(this.Pool.QueryRow(ctx, `SELECT id FROM participants`).Scan(&id))
	this.Require().Equal(1, this.countRows("registry_changes"))
	this.Require().NoError(this.Pool.QueryRow(ctx, `
		SELECT kind, participant_id, participant_name, new_name, environment_id, environment_name, created_at > now() - interval '1 minute'
		FROM registry_changes`,
	).Scan(&kind, &participantID, &name, &newName, &environmentID, &environmentName, &recent))
	this.Equal("participant_renamed", kind)
	this.Equal(id, participantID)
	this.Equal("pay", name)
	this.Equal("payments", newName)
	this.Nil(environmentID)
	this.Nil(environmentName)
	this.True(recent)

	this.Equal(renameParticipantAnswer{http.StatusNotFound, `{"message":"contract participant not found"}`}, this.publishForRenameParticipant("pay"))
	this.Equal(http.StatusOK, this.publishForRenameParticipant("payments").status)
	this.createForRenameParticipant("pay")
}

func (this *IntegrationSuite) TestRenameParticipant_RefusalsRenameNothing() {
	this.createForRenameParticipant("pay", "orders", "petstore_api", "published")
	this.Require().Equal(http.StatusOK, this.publishForRenameParticipant("published").status)
	status, body := this.post("/api/contracts", this.publishBody("petstore_api", "1.0.0",
		contractFragment{"graph.yaml", renameParticipantGraph}, contractFragment{"schema.graphqls", renameParticipantSubgraph}))
	this.Require().Equal(http.StatusOK, status, body)
	names := this.namesForRenameParticipant()
	token := this.renameParticipantAdminToken()

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"not JSON":            {`participant=pay`, http.StatusBadRequest, `{"message":"rename participant invalid input"}`},
		"no participant":      {`{"newName":"payments"}`, http.StatusBadRequest, `{"message":"rename participant invalid input"}`},
		"invalid participant": {`{"participant":"Pay","newName":"payments"}`, http.StatusBadRequest, `{"message":"rename participant invalid input"}`},
		"no new name":         {`{"participant":"pay"}`, http.StatusBadRequest, `{"message":"rename participant invalid input"}`},
		"invalid new name":    {`{"participant":"pay","newName":"Payments"}`, http.StatusBadRequest, `{"message":"participant name must be lowercase letters and digits, words joined by _ or -"}`},
		"current name":        {`{"participant":"pay","newName":"pay"}`, http.StatusBadRequest, `{"message":"new name is the current name"}`},
		"unknown participant": {`{"participant":"unknown","newName":"payments"}`, http.StatusNotFound, `{"message":"participant not found"}`},
		"published":           {`{"participant":"published","newName":"payments"}`, http.StatusConflict, `{"message":"participant already published"}`},
		"taken":               {`{"participant":"pay","newName":"orders"}`, http.StatusConflict, `{"message":"participant already exists"}`},
		"graph name":          {`{"participant":"pay","newName":"petstore_graph"}`, http.StatusConflict, `{"message":"\"petstore_graph\" is a graph name; pick another participant name"}`},
		"route name":          {`{"participant":"pay","newName":"new-participant"}`, http.StatusConflict, `{"message":"\"new-participant\" is reserved for the create participant page; pick another participant name"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(renameParticipantPath, token, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}

	this.Equal(names, this.namesForRenameParticipant())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameParticipant_OnlyTheSignedInAdminMayAsk() {
	this.createForRenameParticipant("pay")
	this.createActiveUser("rui@x.com", "read", "rui-correct-horse-battery")
	credentials := map[string]string{
		"a writer": this.writerToken,
		"a reader": this.signInToApi("rui@x.com", "rui-correct-horse-battery"),
	}
	adminToken := this.renameParticipantAdminToken()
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
			status, _, body := this.postWithToken(renameParticipantPath, credential, renameParticipantBody)

			this.Equal(http.StatusForbidden, status)
			this.JSONEq(`{"message":"forbidden"}`, body)
		})
	}

	status, _, _ := this.postWithToken(renameParticipantPath, "", renameParticipantBody)
	this.Equal(http.StatusUnauthorized, status)
	this.Equal([]string{"pay"}, this.namesForRenameParticipant())
}

func (this *IntegrationSuite) TestRenameParticipant_WithoutItsChangeStoredNothingIsRenamed() {
	ctx := context.Background()
	this.createForRenameParticipant("pay")
	_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes ADD CONSTRAINT refuse_every_change CHECK (false)`)
	this.Require().NoError(err)
	defer func() {
		_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes DROP CONSTRAINT refuse_every_change`)
		this.Require().NoError(err)
	}()

	status, _, _ := this.postWithToken(renameParticipantPath, this.renameParticipantAdminToken(), renameParticipantBody)

	this.Equal(http.StatusInternalServerError, status)
	this.Equal([]string{"pay"}, this.namesForRenameParticipant())
}

func (this *IntegrationSuite) TestRenameParticipant_WaitsForAPublishThatHoldsTheParticipantAndIsRefused() {
	ctx := context.Background()
	this.createForRenameParticipant("pay")
	token := this.renameParticipantAdminToken()
	publish, err := this.Pool.Begin(ctx)
	this.Require().NoError(err)
	defer func() { _ = publish.Rollback(ctx) }()
	_, err = publish.Exec(ctx, `SELECT 1 FROM participants FOR NO KEY UPDATE`)
	this.Require().NoError(err)
	_, err = publish.Exec(ctx, `
		INSERT INTO contract_versions (participant_id, participant_name, version, contract_content)
		SELECT id, name, '1.0.0', '[]' FROM participants`)
	this.Require().NoError(err)

	renamed := make(chan renameParticipantAnswer, 1)
	go func() {
		status, _, body := this.postWithToken(renameParticipantPath, token, renameParticipantBody)
		renamed <- renameParticipantAnswer{status, body}
	}()

	this.waitForTheParticipantLock()
	this.Require().NoError(publish.Commit(ctx))
	this.Equal(renameParticipantAnswer{http.StatusConflict, `{"message":"participant already published"}`}, <-renamed)
	this.Equal([]string{"pay"}, this.namesForRenameParticipant())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameParticipant_APublishThatWaitedForTheRenameFindsNoParticipantAndStoresNothing() {
	ctx := context.Background()
	this.createForRenameParticipant("pay")
	rename, err := this.Pool.Begin(ctx)
	this.Require().NoError(err)
	defer func() { _ = rename.Rollback(ctx) }()
	_, err = rename.Exec(ctx, `SELECT 1 FROM participants FOR UPDATE`)
	this.Require().NoError(err)
	_, err = rename.Exec(ctx, `UPDATE participants SET name = 'payments'`)
	this.Require().NoError(err)

	published := make(chan renameParticipantAnswer, 1)
	go func() { published <- this.publishForRenameParticipant("pay") }()

	this.waitForTheParticipantLock()
	this.Require().NoError(rename.Commit(ctx))
	this.Equal(renameParticipantAnswer{http.StatusNotFound, `{"message":"contract participant not found"}`}, <-published)
	for _, table := range []string{"contracts", "contract_versions", "resources"} {
		this.Equal(0, this.countRows(table), table)
	}
}

func (this *IntegrationSuite) TestRenameParticipant_TwoRenamesAtOnce_OnlyTheFirstRenames() {
	ctx := context.Background()
	this.createForRenameParticipant("pay")
	participants := repository.NewParticipantRepository(this.Components.Databases)
	read, found := participants.FindByName(ctx, "pay")
	this.Require().True(found)

	this.Equal(repository.ParticipantRenamed, participants.Rename(ctx, read, "payments", nil).Outcome)
	this.Equal(repository.RenameParticipantNotFound, participants.Rename(ctx, read, "billing", nil).Outcome)

	this.Equal([]string{"payments"}, this.namesForRenameParticipant())
	this.Equal(1, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestRenameParticipant_TheNameIsCheckedAgainUnderTheLock() {
	ctx := context.Background()
	this.createForRenameParticipant("pay", "orders")
	participants := repository.NewParticipantRepository(this.Components.Databases)
	read, found := participants.FindByName(ctx, "pay")
	this.Require().True(found)

	this.Equal(repository.RenameParticipantNameTaken, participants.Rename(ctx, read, "orders", nil).Outcome)

	this.Equal([]string{"orders", "pay"}, this.namesForRenameParticipant())
	this.Equal(0, this.countRows("registry_changes"))
}
