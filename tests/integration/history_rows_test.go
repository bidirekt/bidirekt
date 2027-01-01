package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

const (
	historyRowsProviderV1 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet: {type: object, properties: {name: {type: string}}}
`
	historyRowsProviderV2 = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet: {type: object, properties: {name: {type: integer}}}
`
	historyRowsConsumer = `contract: bidirekt
consumes:
  pets_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet
schemas:
  Pet: {type: object, properties: {name: {type: string}}}
`
)

type historyRow struct {
	Participant        string  `json:"participant"`
	CurrentParticipant *string `json:"currentParticipant"`
	Version            string  `json:"version"`
	PublicationID      *int64  `json:"publicationId"`
	Environment        struct {
		ID   *int64 `json:"id"`
		Name string `json:"name"`
	} `json:"environment"`
}

type historyRowsAnswer struct {
	Environment struct {
		Deployments int `json:"deployments"`
		Checks      int `json:"checks"`
	} `json:"environment"`
	Events      []historyRow `json:"events"`
	Deployments []historyRow `json:"deployments"`
	Checks      []historyRow `json:"checks"`
	Check       historyRow   `json:"check"`
	Total       int          `json:"total"`
}

func (this *IntegrationSuite) historyRowsPost(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) historyRowsPostWithToken(path, token, body string) {
	status, _, response := this.postWithToken(path, token, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) historyRowsCreate(environments, participants []string) {
	for _, environment := range environments {
		this.historyRowsPost("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range participants {
		this.historyRowsPost("/api/participants", `{"participant":"`+participant+`"}`)
	}
}

func (this *IntegrationSuite) historyRowsPublish(participant, version, content string) {
	this.historyRowsPost("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
}

func (this *IntegrationSuite) historyRowsDeploy(participant, version, environment string) {
	this.historyRowsPost("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) historyRowsCheck(participant, version, environment string) {
	this.historyRowsPost("/api/can-i-deploy", `{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

// historyRowsDeleteParticipant deletes a participant that runs only in the first environment.
func (this *IntegrationSuite) historyRowsDeleteParticipant(participant string) {
	token := this.signInToApi(suiteAdminEmail, suiteAdminSecret)
	this.historyRowsPostWithToken("/api/decommission-participant", token, `{"participant":"`+participant+`","environmentId":1}`)
	this.historyRowsPostWithToken("/api/delete-participant", token, `{"participant":"`+participant+`"}`)
}

func (this *IntegrationSuite) historyRowsExec(statement string) {
	_, err := this.Pool.Exec(context.Background(), statement)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) historyRowsRead(path string) (answer historyRowsAnswer) {
	status, body := this.get(path)
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), &answer))

	return answer
}

func (this *IntegrationSuite) historyRowsPage(path, cookie string) string {
	status, _, page := this.getPage(path, cookie)
	this.Require().Equal(http.StatusOK, status, path)

	return page
}

func (this *IntegrationSuite) historyRowsPayInProd() {
	this.historyRowsCreate([]string{"prod"}, []string{"pay"})
	this.historyRowsPublish("pay", "1.0.0", historyRowsProviderV1)
	this.historyRowsCheck("pay", "1.0.0", "prod")
	this.historyRowsDeploy("pay", "1.0.0", "prod")
}

func (this *IntegrationSuite) TestHistoryRows_ARenamedEnvironmentKeepsTheNameOfTheDayAndLinksToItsPage() {
	this.historyRowsPayInProd()
	token := this.signInToApi(suiteAdminEmail, suiteAdminSecret)
	this.historyRowsPostWithToken("/api/decommission-participant", token, `{"participant":"pay","environmentId":1}`)
	this.historyRowsPostWithToken("/api/environments/rename", token, `{"oldName":"prod","newName":"production"}`)

	cookie := this.signInAsAdmin()
	for _, path := range []string{"/activity", "/participants/pay/checks", "/participants/pay/deployments"} {
		this.Contains(this.historyRowsPage(path, cookie), `<a class="badge env" href="/environments/1">prod</a>`, path)
	}
	this.Contains(this.historyRowsPage("/checks/1", cookie), `<a class="name" href="/environments/1">prod</a>`)
	this.Contains(this.historyRowsPage("/environments/1", cookie), `<h1 class="name">production</h1>`)

	check := this.historyRowsRead("/api/show-check?id=1").Check
	this.Equal("prod", check.Environment.Name)
	this.Equal(int64(1), *check.Environment.ID)
}

func (this *IntegrationSuite) TestHistoryRows_ARenamedParticipantKeepsTheNameOfTheDayAndLinksToWhoItIsToday() {
	this.historyRowsPayInProd()
	this.historyRowsExec(`UPDATE participants SET name = 'payments'`)

	cookie := this.signInAsAdmin()
	for _, path := range []string{"/activity", "/environments/1/checks", "/environments/1/deployments"} {
		page := this.historyRowsPage(path, cookie)
		this.Contains(page, `<a class="name" href="/participants/payments">pay</a>`, path)
		this.Contains(page, `<a class="ver" href="/participants/payments/versions/1.0.0">1.0.0</a>`, path)
	}
	this.Contains(this.historyRowsPage("/environments", cookie), `<a class="name" href="/participants/payments">pay</a>`)
	this.Contains(this.historyRowsPage("/checks/1", cookie), `<a href="/participants/payments">pay</a>`)

	check := this.historyRowsRead("/api/show-check?id=1").Check
	this.Equal("pay", check.Participant)
	this.Equal("payments", *check.CurrentParticipant)
}

func (this *IntegrationSuite) TestHistoryRows_ADeletedParticipantIsPlainTextAndNeverTheNewOneOfItsName() {
	this.historyRowsPayInProd()
	this.historyRowsDeleteParticipant("pay")
	this.historyRowsPost("/api/participants", `{"participant":"pay"}`)

	cookie := this.signInAsAdmin()
	for _, path := range []string{
		"/activity", "/activity?name=pa", "/environments/1/checks", "/environments/1/checks?name=pa",
		"/environments/1/deployments", "/environments/1/deployments?name=pa",
	} {
		page := this.historyRowsPage(path, cookie)
		this.Contains(page, `<span class="name">pay</span>`, path)
		this.Contains(page, `<a class="ver" href="/publications/1">1.0.0</a>`, path)
		this.NotContains(page, `/participants/pay`, path)
	}
	environments := this.historyRowsPage("/environments", cookie)
	this.Contains(environments, `<span class="name">pay</span>`)
	this.NotContains(environments, `/participants/pay`)
	check := this.historyRowsPage("/checks/1", cookie)
	this.Contains(check, `<span class="name">pay</span> <a class="ver" href="/publications/1">1.0.0</a>`)
	this.NotContains(check, `/participants/pay`)

	for path, rows := range map[string]func(historyRowsAnswer) []historyRow{
		"/api/list-activity?type=checks&name=pa":           func(answer historyRowsAnswer) []historyRow { return answer.Events },
		"/api/list-environment-checks?id=1&name=pa":        func(answer historyRowsAnswer) []historyRow { return answer.Checks },
		"/api/list-environment-deployments?id=1&name=pa":   func(answer historyRowsAnswer) []historyRow { return answer.Deployments },
		"/api/show-check?id=1":                             func(answer historyRowsAnswer) []historyRow { return []historyRow{answer.Check} },
		"/api/list-environment-checks?id=1&tab=all&page=1": func(answer historyRowsAnswer) []historyRow { return answer.Checks },
	} {
		listed := rows(this.historyRowsRead(path))
		this.NotEmpty(listed, path)
		for _, row := range listed {
			this.Equal("pay", row.Participant, path)
			this.Nil(row.CurrentParticipant, path)
			this.Equal(int64(1), *row.PublicationID, path)
		}
	}
	_, body := this.get("/api/list-environment-pages")
	this.Contains(body, `"participant":"pay","currentParticipant":null`)
}

func (this *IntegrationSuite) TestHistoryRows_TheTabsOfAnEnvironmentCountTheRowsOfDeletedParticipants() {
	this.historyRowsPayInProd()
	this.historyRowsCreate(nil, []string{"web"})
	this.historyRowsPublish("web", "1.0.0", historyRowsProviderV1)
	this.historyRowsCheck("web", "1.0.0", "prod")
	this.historyRowsDeploy("web", "1.0.0", "prod")
	this.historyRowsDeleteParticipant("pay")

	checks := this.historyRowsRead("/api/list-environment-checks?id=1")
	this.Len(checks.Checks, 2)
	this.Equal(2, checks.Environment.Checks)
	this.Equal(2, checks.Total)
	deployments := this.historyRowsRead("/api/list-environment-deployments?id=1")
	this.Len(deployments.Deployments, 2)
	this.Equal(2, deployments.Environment.Deployments)
	this.Equal(2, deployments.Total)
	this.Equal(2, this.historyRowsRead("/api/list-activity?type=checks").Total)
	this.Equal(2, this.historyRowsRead("/api/list-activity?type=deployments").Total)
	this.Equal(2, this.historyRowsRead("/api/list-activity?type=publications").Total)

	cookie := this.signInAsAdmin()
	this.Contains(this.historyRowsPage("/environments/1/checks", cookie), `Checks <span class="count">2</span>`)
	this.Contains(this.historyRowsPage("/environments/1/deployments", cookie), `Deployments <span class="count">2</span>`)
}

func (this *IntegrationSuite) TestHistoryRows_ADeletedEnvironmentIsPlainText() {
	this.historyRowsPayInProd()
	this.historyRowsExec(`DELETE FROM current_deployments`)
	this.historyRowsExec(`DELETE FROM environments`)

	cookie := this.signInAsAdmin()
	for _, path := range []string{"/activity", "/participants/pay/checks", "/participants/pay/deployments"} {
		page := this.historyRowsPage(path, cookie)
		this.Contains(page, `<span class="badge env">prod</span>`, path)
		this.NotContains(page, `href="/environments/`, path)
	}
	check := this.historyRowsPage("/checks/1", cookie)
	this.Contains(check, `can be deployed to <span class="name">prod</span>`)
	this.NotContains(check, `href="/environments/`)

	checks := this.historyRowsRead("/api/list-participant-checks?name=pay")
	this.Equal(1, checks.Total)
	deployments := this.historyRowsRead("/api/list-participant-deployments?name=pay")
	this.Equal(1, deployments.Total)
	activityChecks := this.historyRowsRead("/api/list-activity?type=checks")
	this.Equal(1, activityChecks.Total)
	activityDeployments := this.historyRowsRead("/api/list-activity?type=deployments")
	this.Equal(1, activityDeployments.Total)
	rows := []historyRow{this.historyRowsRead("/api/show-check?id=1").Check}
	rows = append(rows, checks.Checks...)
	rows = append(rows, deployments.Deployments...)
	rows = append(rows, activityChecks.Events...)
	rows = append(rows, activityDeployments.Events...)
	this.Len(rows, 5)
	for _, row := range rows {
		this.Nil(row.Environment.ID)
		this.Equal("prod", row.Environment.Name)
		this.Equal(int64(1), *row.PublicationID)
	}
}

func (this *IntegrationSuite) TestHistoryRows_WithoutAPublicationTheVersionOfADeletedParticipantHasNoLink() {
	this.historyRowsPayInProd()
	this.historyRowsDeleteParticipant("pay")
	this.historyRowsExec(`UPDATE deployments SET contract_version_id = NULL`)

	this.Nil(this.historyRowsRead("/api/list-environment-deployments?id=1").Deployments[0].PublicationID)
	page := this.historyRowsPage("/environments/1/deployments", this.signInAsAdmin())
	this.Contains(page, `<span class="ver">1.0.0</span>`)
	this.NotContains(page, "/publications/")
}

func (this *IntegrationSuite) TestHistoryRows_TheOverviewCountsOnlyVersionsOfExistingParticipantsAndEveryCheck() {
	this.historyRowsPayInProd()
	this.historyRowsCreate(nil, []string{"web"})
	this.historyRowsPublish("web", "1.0.0", historyRowsProviderV1)
	overview := func() (numbers map[string]int, days string) {
		status, body := this.get("/api/show-overview")
		this.Require().Equal(http.StatusOK, status, body)
		var answer struct {
			Numbers map[string]int  `json:"numbers"`
			Days    json.RawMessage `json:"days"`
		}
		this.Require().NoError(json.Unmarshal([]byte(body), &answer))

		return answer.Numbers, string(answer.Days)
	}
	before, daysBefore := overview()
	this.Require().Equal(2, before["versionsPublished"])

	this.historyRowsDeleteParticipant("pay")

	after, daysAfter := overview()
	this.Equal(1, after["versionsPublished"])
	this.Equal(1, after["checksThisMonth"])
	this.JSONEq(daysBefore, daysAfter)
}

func (this *IntegrationSuite) TestHistoryRows_ADeletedCounterpartIsNeverMergedWithTheNewOneOfItsName() {
	this.historyRowsCreate([]string{"staging", "prod"}, []string{"pets_api", "web"})
	this.historyRowsPublish("pets_api", "1.0.0", historyRowsProviderV1)
	this.historyRowsPublish("pets_api", "2.0.0", historyRowsProviderV2)
	this.historyRowsPublish("web", "1.0.0", historyRowsConsumer)
	this.historyRowsDeploy("web", "1.0.0", "staging")
	this.historyRowsCheck("pets_api", "2.0.0", "staging")
	this.historyRowsDeleteParticipant("web")
	this.historyRowsPost("/api/participants", `{"participant":"web"}`)
	this.historyRowsPublish("web", "1.0.0", historyRowsConsumer)
	this.historyRowsDeploy("web", "1.0.0", "prod")
	this.historyRowsCheck("pets_api", "2.0.0", "prod")

	page := this.historyRowsPage("/compatibility?tab=all&open=pets_api", this.signInAsAdmin())

	linked := strings.Index(page, `<a class="name" href="/participants/web">web</a></span></th>
        <td></td><td><a class="mx-pv bad" href="/checks/2">`)
	plain := strings.Index(page, `<span class="name">web</span></span></th>
        <td><a class="mx-pv bad" href="/checks/1">`)
	this.Positive(linked)
	this.Positive(plain)
	this.Less(linked, plain, "the deleted one comes last")
	_, body := this.get("/api/show-compatibility?tab=all&open=pets_api")
	this.Contains(body, `"name":"web","currentName":null,`)
	this.Contains(body, `"name":"web","currentName":"web",`)
}
