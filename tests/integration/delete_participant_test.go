package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/jackc/pgx/v5"
)

const (
	deleteParticipantName     = "stafit-app"
	deleteParticipantShowPath = "/api/show-participant-deletion?participant=" + deleteParticipantName
	deleteParticipantPath     = "/api/delete-participant"
	deleteParticipantBody     = `{"participant":"` + deleteParticipantName + `"}`

	deleteParticipantProviderV1 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet: {type: object, properties: {name: {type: string}}}
`
	deleteParticipantProviderV2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet: {type: object, properties: {name: {type: integer}}}
`
	deleteParticipantConsumer = `contract: bidirekt
consumes:
  stafit_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet
schemas:
  Pet: {type: object, properties: {name: {type: string}}}
`
	deleteParticipantOwnV1 = `contract: bidirekt
provides:
  rest:
    /app:
      get:
        responses:
          200: App
  graphql:
    graph: app_graph
consumes:
  stafit_api:
    rest:
      /pets:
        get:
          responses:
            200: AppPet
  app_graph:
    graphql:
      query:
        node: {arguments: NodeArgs, returns: MaybeNode}
schemas:
  App: {type: object, properties: {title: {type: string}}}
  AppPet: {type: object, properties: {name: {type: string}}}
  NodeArgs: {type: object, properties: {id: {type: string}}}
  MaybeNode: {type: object, nullable: true, properties: {id: {type: string}}}
`
	deleteParticipantOwnSDL = `extend schema @link(url: "https://specs.apollo.dev/federation/v2.3", import: ["@key"])

type Query {
  node(id: ID!): Node
}

interface Node {
  id: ID!
}

interface Entity implements Node {
  id: ID!
}

type Session implements Entity & Node @key(fields: "id") {
  id: ID!
}
`
	deleteParticipantCallsTheDeleted = `contract: bidirekt
consumes:
  stafit-app:
    rest:
      /app:
        get:
          responses:
            200: ~
`
)

var (
	deleteParticipantCounterpartLinks = regexp.MustCompile(`<div class="cp-links">.*?</div>`)

	deleteParticipantTables = []string{
		"compatibility_check_results", "compatibility_checks", "compatibility_verdicts", "contract_versions", "contracts",
		"current_deployments", "deployments", "field_versions", "fields", "graphql_federation_directives",
		"graphql_graph_members", "graphql_interface_implementations", "graphql_resources", "graphql_root_types",
		"graphql_type_info", "participants", "resource_bodies", "resource_versions", "resources", "rest_resources",
		"schema_versions", "schemas",
	}
	deleteParticipantHistoryTables = []string{"compatibility_check_results", "compatibility_checks", "contract_versions", "deployments"}
)

func (this *IntegrationSuite) mustPostForDeleteParticipant(path, body string) string {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)

	return response
}

func (this *IntegrationSuite) setUpDeleteParticipant(participants ...string) {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForDeleteParticipant("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.mustPostForDeleteParticipant("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) publishForDeleteParticipant(participant, version, content string, environments ...string) {
	this.mustPostForDeleteParticipant("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
	for _, environment := range environments {
		this.deployForDeleteParticipant(participant, version, environment)
	}
}

func (this *IntegrationSuite) deployForDeleteParticipant(participant, version, environment string) {
	this.mustPostForDeleteParticipant("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForDeleteParticipant(participant, version string) (deployable bool, body string) {
	body = this.mustPostForDeleteParticipant("/api/can-i-deploy", `{"participant":"`+participant+`","version":"`+version+`","environment":"production"}`)
	var response struct {
		Deployable bool `json:"deployable"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &response))

	return response.Deployable, body
}

func (this *IntegrationSuite) deleteParticipantAdminToken() string {
	return this.signInToApi(suiteAdminEmail, suiteAdminSecret)
}

func (this *IntegrationSuite) mustDeleteParticipant() {
	status, _, body := this.postWithToken(deleteParticipantPath, this.deleteParticipantAdminToken(), deleteParticipantBody)
	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"participant deleted"}`, body)
}

// Of the environments setUpDeleteParticipant registers, staging is 1 and production 2.
func (this *IntegrationSuite) decommissionForDeleteParticipant(participant string, environmentIDs ...int64) {
	for _, environmentID := range environmentIDs {
		status, _, body := this.postWithToken("/api/decommission-participant", this.deleteParticipantAdminToken(),
			fmt.Sprintf(`{"participant":%q,"environmentId":%d}`, participant, environmentID))
		this.Require().Equal(http.StatusOK, status, body)
	}
}

func (this *IntegrationSuite) deleteParticipantRowCounts() map[string]int {
	counts := map[string]int{}
	for _, table := range deleteParticipantTables {
		counts[table] = this.countRows(table)
	}

	return counts
}

// A row is kept when it has the files of its publication and no longer points to a participant.
func (this *IntegrationSuite) historyOfTheDeletedParticipant() []string {
	rows, err := this.Pool.Query(context.Background(), `
		SELECT concat_ws(' ', h.origin, h.version, h.environment_name, CASE WHEN v.contract_content LIKE '%app_graph%' THEN 'kept' END)
		FROM (
			SELECT 'contract_versions' AS origin, participant_id, participant_name, version, NULL AS environment_name, id AS publication_id
			FROM contract_versions
			UNION ALL
			SELECT 'deployments', participant_id, participant_name, version, environment_name, contract_version_id FROM deployments
			UNION ALL
			SELECT 'compatibility_checks', participant_id, participant_name, version, environment_name, contract_version_id FROM compatibility_checks
		) h
		JOIN contract_versions v ON v.id = h.publication_id AND v.version = h.version
		WHERE h.participant_id IS NULL AND h.participant_name = $1
		ORDER BY 1`, deleteParticipantName)
	this.Require().NoError(err)
	history, err := pgx.AppendRows([]string{}, rows, pgx.RowTo[string])
	this.Require().NoError(err)

	return history
}

// The participant is a REST and GraphQL provider and consumer, with two versions, a rollback and two checks.
func (this *IntegrationSuite) publishTheParticipantToDelete() {
	this.mustPostForDeleteParticipant("/api/participants", deleteParticipantBody)
	for version, content := range map[string]string{
		"1.0.0": deleteParticipantOwnV1,
		"2.0.0": strings.ReplaceAll(deleteParticipantOwnV1, "title", "heading"),
	} {
		this.mustPostForDeleteParticipant("/api/contracts", this.publishBody(deleteParticipantName, version,
			contractFragment{"contract.yaml", content}, contractFragment{"schema.graphqls", deleteParticipantOwnSDL}))
	}
	this.deployForDeleteParticipant(deleteParticipantName, "1.0.0", "staging")
	this.deployForDeleteParticipant(deleteParticipantName, "1.0.0", "production")
	this.deployForDeleteParticipant(deleteParticipantName, "2.0.0", "production")
	this.deployForDeleteParticipant(deleteParticipantName, "1.0.0", "production")
	this.checkForDeleteParticipant(deleteParticipantName, "1.0.0")
	this.checkForDeleteParticipant(deleteParticipantName, "2.0.0")
}

func (this *IntegrationSuite) TestDeleteParticipant_LeavesOnlyItsHistoryBehindAndNoPageOfWhatExistsListsIt() {
	this.setUpDeleteParticipant("stafit_api")
	this.publishForDeleteParticipant("stafit_api", "1.0.0", deleteParticipantProviderV1, "production")
	before := this.deleteParticipantRowCounts()
	this.publishTheParticipantToDelete()
	published := this.deleteParticipantRowCounts()
	for table, count := range published {
		this.Greater(count, before[table], "the participant must have rows in %s for the deletion to be proven there", table)
	}

	this.decommissionForDeleteParticipant(deleteParticipantName, 1, 2)
	this.mustDeleteParticipant()

	expected := before
	for _, table := range deleteParticipantHistoryTables {
		expected[table] = published[table]
	}
	this.Equal(expected, this.deleteParticipantRowCounts())
	this.Equal(0, this.countRows("decommissions"))
	this.Equal([]string{
		"compatibility_checks 1.0.0 production kept",
		"compatibility_checks 2.0.0 production kept",
		"contract_versions 1.0.0 kept",
		"contract_versions 2.0.0 kept",
		"deployments 1.0.0 production kept",
		"deployments 1.0.0 production kept",
		"deployments 1.0.0 staging kept",
		"deployments 2.0.0 production kept",
	}, this.historyOfTheDeletedParticipant())
	cookie := this.signInAsAdmin()
	for _, path := range []string{
		"/", "/participants", "/participants/stafit_api", "/compatibility?tab=all", "/environments/1", "/environments/2",
	} {
		status, _, page := this.getPage(path, cookie)
		this.Equal(http.StatusOK, status, path)
		this.NotContains(page, deleteParticipantName, path)
	}
	for _, path := range []string{"", "/versions", "/deployments", "/checks", "/versions/1.0.0"} {
		status, _, _ := this.getPage("/participants/"+deleteParticipantName+path, cookie)
		this.Equal(http.StatusNotFound, status, path)
	}
	status, _, _ := this.getPage("/graphs/app_graph", cookie)
	this.Equal(http.StatusNotFound, status)
	this.mustPostForDeleteParticipant("/api/participants", `{"participant":"app_graph"}`)
}

// stafit_api 2.0.0 is blocked by the participant, that runs in production and that nobody calls.
func (this *IntegrationSuite) blockByTheParticipantToDelete() (checkID string) {
	this.setUpDeleteParticipant("stafit_api", deleteParticipantName)
	this.publishForDeleteParticipant("stafit_api", "1.0.0", deleteParticipantProviderV1, "production")
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer, "production")
	this.publishForDeleteParticipant("stafit_api", "2.0.0", deleteParticipantProviderV2)
	deployable, body := this.checkForDeleteParticipant("stafit_api", "2.0.0")
	this.Require().False(deployable)
	this.Require().Contains(body, `"`+deleteParticipantName+`"`)
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id::text FROM compatibility_checks`).Scan(&checkID))

	return checkID
}

func (this *IntegrationSuite) TestDeleteParticipant_ACheckOfAnotherStillOpensWithTheSameAnswerAndNoLink() {
	checkID := this.blockByTheParticipantToDelete()
	cookie := this.signInAsAdmin()
	_, _, pageBefore := this.getPage("/checks/"+checkID, cookie)
	this.Require().Contains(pageBefore, `href="/participants/`+deleteParticipantName+`"`)
	_, before := this.get("/api/show-check?id=" + checkID)

	this.decommissionForDeleteParticipant(deleteParticipantName, 2)
	this.mustDeleteParticipant()

	status, _, page := this.getPage("/checks/"+checkID, cookie)
	this.Equal(http.StatusOK, status)
	this.Equal(deleteParticipantCounterpartLinks.ReplaceAllString(pageBefore, ""), page)
	this.Contains(page, `<span class="name">`+deleteParticipantName+`</span>`)
	this.NotContains(page, "/participants/"+deleteParticipantName)

	status, after := this.get("/api/show-check?id=" + checkID)
	this.Equal(http.StatusOK, status)
	this.Require().Contains(before, `"registered":true`)
	this.Require().Contains(before, `"currentName":"`+deleteParticipantName+`"`)
	this.JSONEq(strings.NewReplacer(
		`"registered":true`, `"registered":false`,
		`"currentName":"`+deleteParticipantName+`"`, `"currentName":null`,
	).Replace(before), after)

	var counterpart, verdictOne, verdictTwo *int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT counterpart_participant_id, verdict_contract_id_one, verdict_contract_id_two FROM compatibility_check_results`,
	).Scan(&counterpart, &verdictOne, &verdictTwo))
	this.Nil(counterpart)
	this.Nil(verdictOne)
	this.Nil(verdictTwo)
}

func (this *IntegrationSuite) TestDeleteParticipant_ABlockedParticipantStaysBlockedUntilItsNextCanIDeploy() {
	this.blockByTheParticipantToDelete()

	this.decommissionForDeleteParticipant(deleteParticipantName, 2)
	this.mustDeleteParticipant()

	cookie := this.signInAsAdmin()
	pages := []string{"/", "/activity", "/compatibility", "/compatibility?tab=all&open=stafit_api", "/participants/stafit_api", "/participants/stafit_api/checks"}
	for _, path := range pages {
		status, _, page := this.getPage(path, cookie)
		this.Equal(http.StatusOK, status, path)
		this.Contains(page, "Blocked", path)
		this.Contains(page, deleteParticipantName, path)
		this.NotContains(page, "/participants/"+deleteParticipantName, path)
	}

	deployable, body := this.checkForDeleteParticipant("stafit_api", "2.0.0")

	this.True(deployable)
	this.NotContains(body, deleteParticipantName)
	_, _, page := this.getPage("/compatibility?tab=all&open=stafit_api", cookie)
	this.NotContains(page, deleteParticipantName)
}

func (this *IntegrationSuite) TestDeleteParticipant_PublishingAndDeployingAnswerAsForAnUnknownParticipant() {
	this.setUpDeleteParticipant(deleteParticipantName)
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer, "production")
	this.decommissionForDeleteParticipant(deleteParticipantName, 2)
	this.mustDeleteParticipant()

	for name, send := range map[string]func(participant string) (int, string){
		"publish": func(participant string) (int, string) {
			return this.post("/api/contracts", this.publishBody(participant, "1.0.0", contractFragment{"contract.yaml", deleteParticipantConsumer}))
		},
		"record deployment": func(participant string) (int, string) {
			return this.post("/api/deployments", `{"participant":"`+participant+`","version":"1.0.0","environment":"production"}`)
		},
	} {
		this.Run(name, func() {
			status, body := send(deleteParticipantName)
			unknownStatus, unknownBody := send("never_created")

			this.Equal(http.StatusNotFound, status)
			this.Equal(unknownStatus, status)
			this.Equal(unknownBody, body)
		})
	}
}

func (this *IntegrationSuite) TestDeleteParticipant_CreatedAgainItStartsAsNeverPublished() {
	checkID := this.blockByTheParticipantToDelete()
	this.decommissionForDeleteParticipant(deleteParticipantName, 2)
	this.mustDeleteParticipant()

	response := this.mustPostForDeleteParticipant("/api/participants", deleteParticipantBody)

	this.JSONEq(`{"message":"participant created"}`, response)
	status, body := this.get("/api/show-participant-overview?name=" + deleteParticipantName)
	this.Require().Equal(http.StatusOK, status, body)
	var overview struct {
		Participant struct {
			LatestVersion *string `json:"latestVersion"`
			Versions      int     `json:"versions"`
			Deployments   int     `json:"deployments"`
			Checks        int     `json:"checks"`
		} `json:"participant"`
		States []any `json:"states"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &overview))
	this.Nil(overview.Participant.LatestVersion)
	this.Zero(overview.Participant.Versions)
	this.Zero(overview.Participant.Deployments)
	this.Zero(overview.Participant.Checks)
	this.Empty(overview.States)
	_, check := this.get("/api/show-check?id=" + checkID)
	this.Contains(check, `"registered":false`)

	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer, "production")
	deployable, _ := this.checkForDeleteParticipant("stafit_api", "2.0.0")
	this.False(deployable)
}

func (this *IntegrationSuite) TestShowParticipantDeletion_AnswersWhatWouldGoAndWhatBlocksIt() {
	this.setUpDeleteParticipant("stafit_api", "stafit_site")
	this.publishForDeleteParticipant("stafit_api", "1.0.0", deleteParticipantProviderV1)
	this.publishTheParticipantToDelete()
	this.publishForDeleteParticipant("stafit_site", "1.0.0", deleteParticipantCallsTheDeleted, "production")

	status, _, body := this.getWithToken(deleteParticipantShowPath, this.deleteParticipantAdminToken())

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
		"message": "participant deletion",
		"participant": "stafit-app",
		"versions": 2,
		"deployments": 4,
		"checks": 2,
		"environments": ["staging", "production"],
		"runningIn": [{"id": 1, "name": "staging", "version": "1.0.0"}, {"id": 2, "name": "production", "version": "1.0.0"}],
		"dependents": [{"participant": "stafit_site", "environments": ["production"], "newestPublished": true}],
		"brokenGraphs": [],
		"lostGraphs": []
	}`, body)
	this.Equal(3, this.countRows("participants"))
}

func (this *IntegrationSuite) TestShowParticipantDeletion_ANeverPublishedParticipantHasEmptyListsAndIsDeletedEvenWhenNamed() {
	this.setUpDeleteParticipant(deleteParticipantName, "stafit_site")
	this.publishForDeleteParticipant("stafit_site", "1.0.0", deleteParticipantCallsTheDeleted, "production")

	status, _, body := this.getWithToken(deleteParticipantShowPath, this.deleteParticipantAdminToken())

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{
		"message": "participant deletion",
		"participant": "stafit-app",
		"versions": 0,
		"deployments": 0,
		"checks": 0,
		"environments": [],
		"runningIn": [],
		"dependents": [],
		"brokenGraphs": [],
		"lostGraphs": []
	}`, body)
	this.mustDeleteParticipant()
	this.Equal(1, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipant_IsStoredAsAChangeWithTheNameAndNoParticipant() {
	this.setUpDeleteParticipant(deleteParticipantName, "stafit_app")

	this.mustDeleteParticipant()

	var kind, name string
	var participantID, environmentID *int64
	var environmentName, newName *string
	var recent bool
	this.Require().Equal(1, this.countRows("registry_changes"))
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `
		SELECT kind, participant_name, participant_id, environment_id, environment_name, new_name, created_at > now() - interval '1 minute'
		FROM registry_changes`,
	).Scan(&kind, &name, &participantID, &environmentID, &environmentName, &newName, &recent))
	this.Equal("participant_deleted", kind)
	this.Equal(deleteParticipantName, name)
	this.Nil(participantID)
	this.Nil(environmentID)
	this.Nil(environmentName)
	this.Nil(newName)
	this.True(recent)
}

func (this *IntegrationSuite) TestDeleteParticipant_WithoutItsChangeStoredNothingIsDeleted() {
	ctx := context.Background()
	this.setUpDeleteParticipant(deleteParticipantName)
	_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes ADD CONSTRAINT refuse_every_change CHECK (false)`)
	this.Require().NoError(err)
	defer func() {
		_, err := this.Pool.Exec(ctx, `ALTER TABLE registry_changes DROP CONSTRAINT refuse_every_change`)
		this.Require().NoError(err)
	}()

	status, _, _ := this.postWithToken(deleteParticipantPath, this.deleteParticipantAdminToken(), deleteParticipantBody)

	this.Equal(http.StatusInternalServerError, status)
	this.Equal(1, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipant_InUse_IsRefusedAndNothingIsDeleted() {
	this.setUpDeleteParticipant(deleteParticipantName, "stafit_app")
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer, "production")
	this.publishForDeleteParticipant("stafit_app", "1.0.0", deleteParticipantCallsTheDeleted)
	before := this.deleteParticipantRowCounts()

	status, _, body := this.postWithToken(deleteParticipantPath, this.deleteParticipantAdminToken(), deleteParticipantBody)

	this.Equal(http.StatusConflict, status)
	this.JSONEq(`{
		"message": "participant is in use",
		"runningIn": [{"id": 2, "name": "production", "version": "1.0.0"}],
		"dependents": [{"participant": "stafit_app", "environments": [], "newestPublished": true}],
		"brokenGraphs": []
	}`, body)
	this.Equal(before, this.deleteParticipantRowCounts())
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestDeleteParticipant_WorksTheDependentsOutAgain() {
	this.setUpDeleteParticipant(deleteParticipantName, "stafit_site")
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer)
	token := this.deleteParticipantAdminToken()
	_, _, shown := this.getWithToken(deleteParticipantShowPath, token)
	this.Require().Contains(shown, `"dependents":[]`)
	this.publishForDeleteParticipant("stafit_site", "1.0.0", deleteParticipantCallsTheDeleted)

	status, _, _ := this.postWithToken(deleteParticipantPath, token, deleteParticipantBody)

	this.Equal(http.StatusConflict, status)
	this.Equal(2, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipant_CallingItselfDoesNotBlockIt() {
	this.setUpDeleteParticipant(deleteParticipantName)
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantCallsTheDeleted, "production")
	this.decommissionForDeleteParticipant(deleteParticipantName, 2)

	this.mustDeleteParticipant()

	this.Equal(0, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipant_RefusesAMissingOrInvalidNameAndAnUnknownParticipant() {
	token := this.deleteParticipantAdminToken()

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"not JSON":     {`participant=stafit-app`, http.StatusBadRequest, `{"message":"delete participant invalid input"}`},
		"no name":      {`{}`, http.StatusBadRequest, `{"message":"delete participant invalid input"}`},
		"invalid name": {`{"participant":"Stafit App"}`, http.StatusBadRequest, `{"message":"delete participant invalid input"}`},
		"unknown":      {deleteParticipantBody, http.StatusNotFound, `{"message":"participant not found"}`},
	} {
		this.Run("delete "+name, func() {
			status, _, body := this.postWithToken(deleteParticipantPath, token, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}

	for name, refused := range map[string]struct {
		path     string
		status   int
		response string
	}{
		"no name":      {"/api/show-participant-deletion", http.StatusBadRequest, `{"message":"invalid name"}`},
		"invalid name": {"/api/show-participant-deletion?participant=Stafit", http.StatusBadRequest, `{"message":"invalid name"}`},
		"unknown":      {deleteParticipantShowPath, http.StatusNotFound, `{"message":"participant not found"}`},
	} {
		this.Run("show "+name, func() {
			status, _, body := this.getWithToken(refused.path, token)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
}

func (this *IntegrationSuite) TestDeleteParticipant_OnlyTheSignedInAdminMayAsk() {
	this.setUpDeleteParticipant(deleteParticipantName)
	this.createActiveUser("rui@x.com", "read", "rui-correct-horse-battery")
	credentials := map[string]string{
		"a writer": this.writerToken,
		"a reader": this.signInToApi("rui@x.com", "rui-correct-horse-battery"),
	}
	adminToken := this.deleteParticipantAdminToken()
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
			status, _, body := this.getWithToken(deleteParticipantShowPath, credential)
			this.Equal(http.StatusForbidden, status)
			this.JSONEq(`{"message":"forbidden"}`, body)

			status, _, body = this.postWithToken(deleteParticipantPath, credential, deleteParticipantBody)
			this.Equal(http.StatusForbidden, status)
			this.JSONEq(`{"message":"forbidden"}`, body)
		})
	}

	status, _, _ := this.postWithToken(deleteParticipantPath, "", deleteParticipantBody)
	this.Equal(http.StatusUnauthorized, status)
	this.Equal(1, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipant_WaitsForAPublishThatHoldsTheParticipant() {
	ctx := context.Background()
	this.setUpDeleteParticipant(deleteParticipantName)
	participants := repository.NewParticipantRepository(this.Components.Databases)
	participant, found := participants.FindByName(ctx, deleteParticipantName)
	this.Require().True(found)
	publish, err := this.Pool.Begin(ctx)
	this.Require().NoError(err)
	defer func() { _ = publish.Rollback(ctx) }()
	_, err = publish.Exec(ctx, `SELECT 1 FROM participants WHERE id = $1 FOR NO KEY UPDATE`, participant.ID)
	this.Require().NoError(err)

	deleted := make(chan repository.DeleteParticipantOutcome, 1)
	go func() { deleted <- participants.Delete(ctx, participant.ID) }()

	this.Never(func() bool { return len(deleted) > 0 }, 300*time.Millisecond, 20*time.Millisecond)
	this.Require().NoError(publish.Commit(ctx))
	this.Equal(repository.ParticipantDeleted, <-deleted)
	this.Equal(repository.DeleteParticipantNotFound, participants.Delete(ctx, participant.ID), "a participant already deleted is not deleted again")
}

func (this *IntegrationSuite) TestDeleteParticipant_ADeploymentRecordedAfterTheQuestionKeepsIt() {
	ctx := context.Background()
	this.setUpDeleteParticipant(deleteParticipantName)
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer, "production")
	participants := repository.NewParticipantRepository(this.Components.Databases)
	participant, found := participants.FindByName(ctx, deleteParticipantName)
	this.Require().True(found)

	this.Equal(repository.DeleteParticipantRuns, participants.Delete(ctx, participant.ID))

	this.Equal(1, this.countRows("participants"))
	this.Equal(1, this.countRows("current_deployments"))
	this.Equal(0, this.countRows("registry_changes"))
}

func (this *IntegrationSuite) TestDeleteParticipant_OnlyRunningSomewhereIsEnoughToRefuseIt() {
	this.setUpDeleteParticipant(deleteParticipantName)
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer, "production", "staging")
	this.publishForDeleteParticipant(deleteParticipantName, "2.0.0", deleteParticipantConsumer, "staging")

	status, _, body := this.postWithToken(deleteParticipantPath, this.deleteParticipantAdminToken(), deleteParticipantBody)

	this.Equal(http.StatusConflict, status)
	this.JSONEq(`{
		"message": "participant is in use",
		"runningIn": [{"id": 1, "name": "staging", "version": "2.0.0"}, {"id": 2, "name": "production", "version": "1.0.0"}],
		"dependents": [],
		"brokenGraphs": []
	}`, body)
	this.Equal(1, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipant_PublishedAndNeverDeployed_IsDeleted() {
	this.setUpDeleteParticipant(deleteParticipantName)
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer)

	this.mustDeleteParticipant()

	this.Equal(0, this.countRows("participants"))
}

func (this *IntegrationSuite) TestDeleteParticipant_AConsumerCountsUntilItIsDecommissionedEverywhere() {
	this.setUpDeleteParticipant(deleteParticipantName, "stafit_site")
	this.publishForDeleteParticipant(deleteParticipantName, "1.0.0", deleteParticipantConsumer)
	this.publishForDeleteParticipant("stafit_site", "1.0.0", deleteParticipantCallsTheDeleted, "staging", "production")
	dependentsOf := func() string {
		_, _, body := this.getWithToken(deleteParticipantShowPath, this.deleteParticipantAdminToken())
		var shown struct {
			Dependents json.RawMessage `json:"dependents"`
		}
		this.Require().NoError(json.Unmarshal([]byte(body), &shown))

		return string(shown.Dependents)
	}

	this.decommissionForDeleteParticipant("stafit_site", 1)
	this.JSONEq(`[{"participant": "stafit_site", "environments": ["production"], "newestPublished": true}]`, dependentsOf())

	this.decommissionForDeleteParticipant("stafit_site", 2)
	this.JSONEq(`[]`, dependentsOf())
	this.mustDeleteParticipant()
	this.Equal(1, this.countRows("participants"))
}
