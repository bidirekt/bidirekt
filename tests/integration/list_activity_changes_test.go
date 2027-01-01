package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const activityChangesContract = `contract: bidirekt
provides:
  rest:
    /pay:
      get:
        responses:
          200: ~
`

var activityChangesTimes = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

type activityChangesAnswer struct {
	Types        []string          `json:"types"`
	Environments []json.RawMessage `json:"environments"`
	Events       []struct {
		Kind string    `json:"kind"`
		ID   int64     `json:"id"`
		At   time.Time `json:"at"`
	} `json:"events"`
	Total int `json:"total"`
}

func (this *IntegrationSuite) activityChangesPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) activityChangesExec(statement string) {
	_, err := this.Pool.Exec(context.Background(), statement)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) activityChangesRead(query string) (answer activityChangesAnswer, body string) {
	status, body := this.get("/api/list-activity" + query)
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), &answer))

	return answer, body
}

func (this *IntegrationSuite) activityChangesKinds(query string) []string {
	answer, _ := this.activityChangesRead(query)
	kinds := make([]string, 0, len(answer.Events))
	for _, event := range answer.Events {
		kinds = append(kinds, event.Kind)
	}
	this.Len(kinds, answer.Total)

	return kinds
}

func (this *IntegrationSuite) activityChangesPublish(participant, version string) {
	this.activityChangesPost("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", activityChangesContract}))
}

// pay was renamed to payments, prod (1) to production, cart and qa were deleted, and payments was decommissioned in
// staging (2) and reactivated there.
func (this *IntegrationSuite) activityChangesSeed() {
	for _, environment := range []string{"production", "staging"} {
		this.activityChangesPost("/api/environments", `{"environment":"`+environment+`"}`)
	}
	this.activityChangesPost("/api/participants", `{"participant":"payments"}`)
	this.activityChangesExec(`
		INSERT INTO registry_changes (kind, participant_id, participant_name, environment_id, environment_name, new_name, created_at) VALUES
			('participant_renamed',        1,    'pay',      NULL, NULL,      'payments',   '2026-01-01T10:00:00Z'),
			('participant_decommissioned', 1,    'payments', 2,    'staging', NULL,         '2026-01-01T11:00:00Z'),
			('participant_reactivated',    1,    'payments', 2,    'staging', NULL,         '2026-01-01T12:00:00Z'),
			('participant_deleted',        NULL, 'cart',     NULL, NULL,      NULL,         '2026-01-01T13:00:00Z'),
			('environment_renamed',        NULL, NULL,       1,    'prod',    'production', '2026-01-01T14:00:00Z'),
			('environment_deleted',        NULL, NULL,       NULL, 'qa',      NULL,         '2026-01-01T15:00:00Z')`)
}

func (this *IntegrationSuite) TestListActivityChanges_TheApiAnswersEachKind() {
	this.activityChangesSeed()

	_, body := this.activityChangesRead("?type=changes")

	rest := `"version": "", "publicationId": null, "deployable": false, "rolledBack": false, "breaking": {"breaks": [], "needsDeployed": [], "text": []}`
	this.JSONEq(`{
		"message": "activity listed",
		"type": "changes",
		"types": ["all", "publications", "deployments", "checks", "blocked", "changes"],
		"environments": [{"id": 1, "name": "production"}, {"id": 2, "name": "staging"}],
		"environment": null,
		"events": [
			{"kind": "environment_deleted", "id": 6, "at": "<time>", "participant": "", "currentParticipant": null,
				"environment": {"id": null, "name": "qa"}, "name": "qa", "newName": null, `+rest+`},
			{"kind": "environment_renamed", "id": 5, "at": "<time>", "participant": "", "currentParticipant": null,
				"environment": {"id": 1, "name": "prod"}, "name": "prod", "newName": "production", `+rest+`},
			{"kind": "participant_deleted", "id": 4, "at": "<time>", "participant": "cart", "currentParticipant": null,
				"environment": null, "name": "cart", "newName": null, `+rest+`},
			{"kind": "participant_reactivated", "id": 3, "at": "<time>", "participant": "payments", "currentParticipant": "payments",
				"environment": {"id": 2, "name": "staging"}, "name": null, "newName": null, `+rest+`},
			{"kind": "participant_decommissioned", "id": 2, "at": "<time>", "participant": "payments", "currentParticipant": "payments",
				"environment": {"id": 2, "name": "staging"}, "name": null, "newName": null, `+rest+`},
			{"kind": "participant_renamed", "id": 1, "at": "<time>", "participant": "pay", "currentParticipant": "payments",
				"environment": null, "name": "pay", "newName": "payments", `+rest+`}
		],
		"page": 1,
		"pageCount": 1,
		"total": 6
	}`, activityChangesTimes.ReplaceAllString(body, `"<time>"`))
}

func (this *IntegrationSuite) TestListActivityChanges_ThePageNamesEachKind() {
	this.activityChangesSeed()

	_, _, page := this.getPage("/activity?type=changes", this.signInAsAdmin())

	previous := 0
	for _, row := range []string{
		`Environment deleted</span></td>
        <td></td>
        <td><span class="badge env">qa</span></td>
        <td class="muted"></td>`,
		`Environment renamed</span></td>
        <td></td>
        <td><a class="badge env" href="/environments/1">prod</a></td>
        <td class="muted">new name: <span class="name">production</span></td>`,
		`Participant deleted</span></td>
        <td><span class="name">cart</span></td>
        <td></td>
        <td class="muted"></td>`,
		`Reactivated</span></td>
        <td><a class="name" href="/participants/payments">payments</a></td>
        <td><a class="badge env" href="/environments/2">staging</a></td>
        <td class="muted"></td>`,
		`Decommissioned</span></td>
        <td><a class="name" href="/participants/payments">payments</a></td>
        <td><a class="badge env" href="/environments/2">staging</a></td>
        <td class="muted"></td>`,
		`Participant renamed</span></td>
        <td><a class="name" href="/participants/payments">pay</a></td>
        <td></td>
        <td class="muted">new name: <span class="name">payments</span></td>`,
	} {
		index := strings.Index(page, row)
		this.Greater(index, previous, row)
		previous = index
	}
	this.NotContains(page, "Deployed</span>")
	this.NotContains(page, "Blocked</a>")
	this.Contains(page, `Showing 1–6 of 6`)
}

func (this *IntegrationSuite) TestListActivityChanges_TheFiltersFollowWhatEachChangeIsAbout() {
	this.activityChangesSeed()
	this.activityChangesPublish("payments", "1.0.0")

	for query, kinds := range map[string][]string{
		"": {
			"publication", "environment_deleted", "environment_renamed", "participant_deleted",
			"participant_reactivated", "participant_decommissioned", "participant_renamed",
		},
		"?type=publications":               {"publication"},
		"?type=deployments":                {},
		"?type=checks":                     {},
		"?type=blocked":                    {},
		"?environment=1":                   {"environment_renamed"},
		"?environment=2":                   {"participant_reactivated", "participant_decommissioned"},
		"?environment=2&name=pay":          {"participant_reactivated", "participant_decommissioned"},
		"?environment=1&name=prod":         {},
		"?environment=1&type=publications": {},
		"?name=cart":                       {"participant_deleted"},
		"?name=prod":                       {},
		"?name=qa":                         {},
		"?type=changes&name=PAYMENTS":      {"participant_reactivated", "participant_decommissioned", "participant_renamed"},
	} {
		this.Equal(kinds, this.activityChangesKinds(query), query)
	}
	answer, _ := this.activityChangesRead("")
	this.Len(answer.Environments, 2, "a deleted environment is not offered")
}

func (this *IntegrationSuite) TestListActivityChanges_ARenameIsFoundByItsOldAndByItsNewName() {
	this.activityChangesPost("/api/participants", `{"participant":"invoices"}`)
	this.activityChangesExec(`
		INSERT INTO registry_changes (kind, participant_id, participant_name, new_name) VALUES ('participant_renamed', 1, 'billing', 'invoices')`)

	for _, statement := range []string{`SELECT 1`, `DELETE FROM participants`} {
		this.activityChangesExec(statement)
		for _, name := range []string{"billing", "invoices", "Bill", "voice"} {
			this.Equal([]string{"participant_renamed"}, this.activityChangesKinds("?name="+name), name+" after "+statement)
		}
	}
	this.Empty(this.activityChangesKinds("?name=payments"))
}

func (this *IntegrationSuite) TestListActivityChanges_ARenameOfADeletedParticipantOrEnvironmentIsPlainText() {
	this.activityChangesSeed()
	this.activityChangesExec(`DELETE FROM participants`)
	this.activityChangesExec(`DELETE FROM environments`)

	_, body := this.activityChangesRead("?type=changes")
	this.Contains(body, `"environment":{"id":null,"name":"prod"},"name":"prod","newName":"production"`)
	this.Contains(body, `"participant":"pay","currentParticipant":null`)

	_, _, page := this.getPage("/activity?type=changes", this.signInAsAdmin())
	this.Contains(page, `<span class="name">pay</span>`)
	this.Contains(page, `<span class="badge env">prod</span>`)
	this.NotContains(page, `href="/participants/`)
	this.NotContains(page, `href="/environments/`)
}

func (this *IntegrationSuite) TestListActivityChanges_ADeletedParticipantLeavesItsDeletionAndItsPublication() {
	this.activityChangesPost("/api/participants", `{"participant":"pay"}`)
	this.activityChangesPublish("pay", "1.0.0")
	status, _, body := this.postWithToken("/api/delete-participant", this.signInToApi(suiteAdminEmail, suiteAdminSecret), `{"participant":"pay"}`)
	this.Require().Equal(http.StatusOK, status, body)
	this.activityChangesPost("/api/participants", `{"participant":"pay"}`)

	this.Equal([]string{"participant_deleted", "publication"}, this.activityChangesKinds("?name=pay"))

	_, _, page := this.getPage("/activity", this.signInAsAdmin())
	this.Contains(page, `Participant deleted</span></td>
        <td><span class="name">pay</span></td>`)
	this.Contains(page, `Published</a></td>
        <td><span class="name">pay</span> <a class="ver" href="/publications/1">1.0.0</a></td>`)
	this.NotContains(page, `href="/participants/pay`)
}

func (this *IntegrationSuite) TestListActivityChanges_APublicationKeepsItsDateAndIsListedOncePerVersion() {
	this.activityChangesPost("/api/participants", `{"participant":"pay"}`)
	this.activityChangesPublish("pay", "1.0.0")
	this.activityChangesExec(`UPDATE contract_versions SET created_at = '2026-01-02T03:04:05Z'`)

	this.activityChangesPublish("pay", "1.0.0")

	answer, _ := this.activityChangesRead("")
	this.Require().Len(answer.Events, 1)
	this.Equal("publication", answer.Events[0].Kind)
	this.Equal("2026-01-02T03:04:05Z", answer.Events[0].At.UTC().Format(time.RFC3339))

	this.activityChangesPublish("pay", "1.1.0")
	this.Equal([]string{"publication", "publication"}, this.activityChangesKinds(""))
}

func (this *IntegrationSuite) TestListActivityChanges_TheTypesAreThereWithNoEvents() {
	answer, body := this.activityChangesRead("")

	this.Equal([]string{"all", "publications", "deployments", "checks", "blocked", "changes"}, answer.Types)
	this.Contains(body, `"events":[]`)
}

func (this *IntegrationSuite) TestListActivityChanges_EventsOfTheSameMomentAndIDAreEachListedOnceAcrossPages() {
	this.activityChangesPost("/api/environments", `{"environment":"prod"}`)
	this.activityChangesPost("/api/participants", `{"participant":"pay"}`)
	this.activityChangesExec(`
		INSERT INTO contract_versions (participant_id, participant_name, version, contract_content, created_at)
		SELECT 1, 'pay', n::text, '[]', '2026-01-01T00:00:00Z' FROM generate_series(1, 15) n`)
	this.activityChangesExec(`
		INSERT INTO deployments (participant_id, participant_name, version, environment_id, environment_name, rollback, deployed_at)
		SELECT 1, 'pay', n::text, 1, 'prod', false, '2026-01-01T00:00:00Z' FROM generate_series(1, 15) n`)
	this.activityChangesExec(`
		INSERT INTO compatibility_checks (participant_id, participant_name, version, environment_id, environment_name, deployable, created_at)
		SELECT 1, 'pay', n::text, 1, 'prod', true, '2026-01-01T00:00:00Z' FROM generate_series(1, 15) n`)
	this.activityChangesExec(`
		INSERT INTO registry_changes (kind, participant_name, created_at)
		SELECT 'participant_deleted', 'cart', '2026-01-01T00:00:00Z' FROM generate_series(1, 15) n`)

	listed := map[string]bool{}
	for _, page := range []string{"1", "2", "3"} {
		answer, _ := this.activityChangesRead("?page=" + page)
		this.Equal(60, answer.Total)
		for _, event := range answer.Events {
			listed[event.Kind+" "+strconv.FormatInt(event.ID, 10)] = true
		}
	}
	this.Len(listed, 60)
}

func (this *IntegrationSuite) TestRegistryChanges_EachKindCarriesExactlyItsOwnNames() {
	for name, values := range map[string]string{
		"unknown kind":                        `('participant_created', 'pay', NULL, NULL)`,
		"participant deletion without a name": `('participant_deleted', NULL, NULL, NULL)`,
		"participant deletion with a new one": `('participant_deleted', 'pay', NULL, 'payments')`,
		"decommission without environment":    `('participant_decommissioned', 'pay', NULL, NULL)`,
		"rename without a new name":           `('environment_renamed', NULL, 'prod', NULL)`,
		"environment change of a participant": `('environment_deleted', 'pay', 'prod', NULL)`,
	} {
		this.Run(name, func() {
			_, err := this.Pool.Exec(context.Background(), `INSERT INTO registry_changes (kind, participant_name, environment_name, new_name) VALUES `+values)

			this.ErrorContains(err, "violates check constraint")
		})
	}
}
