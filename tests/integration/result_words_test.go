package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

const resultWordsPaymentsContract = `contract: bidirekt
provides:
  rest:
    /charges:
      get:
        responses:
          200: ~
`

const resultWordsCheckoutContract = `contract: bidirekt
consumes:
  payments:
    rest:
      /refunds:
        get:
          responses:
            200: ~
  catalog:
    rest:
      /products:
        get:
          responses:
            200: ~
`

const resultWordsCatalogContract = `contract: bidirekt
provides:
  rest:
    /products:
      get:
        responses:
          200: ~
`

// resultWords is what a state or a check is called, and why it is blocked.
type resultWords struct {
	Label    string
	Breaking string
}

type resultWordsBody struct {
	Label       *string `json:"label"`
	Environment struct {
		Name string `json:"name"`
	} `json:"environment"`
	Breaking struct {
		Text phraseJSON `json:"text"`
	} `json:"breaking"`
}

func (this *IntegrationSuite) postForResultWords(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) getForResultWords(path string, answer any) {
	status, body := this.get(path)
	this.Require().Equalf(http.StatusOK, status, "GET %s: %s", path, body)
	this.Require().NoError(json.Unmarshal([]byte(body), answer))
}

// checkout 2.0 is blocked in production, not checked in staging and decommissioned in qa; payments
// 1.0 runs in production, can deploy to staging and isn't checked in qa; payments 0.9 ran in production.
func (this *IntegrationSuite) setupForResultWords() {
	for _, environment := range []string{"production", "staging", "qa"} {
		this.postForResultWords("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"payments", "catalog", "checkout"} {
		this.postForResultWords("/api/participants", `{"participant":"`+participant+`"}`)
	}
	for _, published := range []struct{ participant, version, content string }{
		{"payments", "0.9", resultWordsPaymentsContract + "schemas: {Old: {type: string}}\n"},
		{"payments", "1.0", resultWordsPaymentsContract},
		{"catalog", "1.0", resultWordsCatalogContract},
		{"checkout", "1.0", "contract: bidirekt\nschemas: {}\n"},
		{"checkout", "2.0", resultWordsCheckoutContract},
	} {
		this.postForResultWords("/api/contracts", this.publishBody(published.participant, published.version, contractFragment{"api.yaml", published.content}))
	}
	for _, deployed := range []struct{ participant, version, environment string }{
		{"payments", "0.9", "production"}, {"payments", "1.0", "production"}, {"checkout", "1.0", "staging"}, {"checkout", "1.0", "qa"},
	} {
		this.postForResultWords("/api/deployments", fmt.Sprintf(`{"participant":%q,"version":%q,"environment":%q}`, deployed.participant, deployed.version, deployed.environment))
	}
	status, _, body := this.postWithToken("/api/decommission-participant", this.signInToApi(suiteAdminEmail, suiteAdminSecret), `{"participant":"checkout","environmentId":3}`)
	this.Require().Equal(http.StatusOK, status, body)

	this.postForResultWords("/api/can-i-deploy", `{"participant":"checkout","version":"2.0","environment":"production"}`)
	this.postForResultWords("/api/can-i-deploy", `{"participant":"payments","version":"1.0","environment":"staging"}`)
}

const resultWordsBlocked = "breaks payments · needs catalog deployed"

func (this *IntegrationSuite) wordsByEnvironment(states []resultWordsBody) map[string]resultWords {
	words := make(map[string]resultWords, len(states))
	for _, state := range states {
		this.Require().NotNil(state.Label)
		this.Require().NotNil(state.Breaking.Text)
		words[state.Environment.Name] = resultWords{*state.Label, state.Breaking.Text.String()}
	}

	return words
}

func (this *IntegrationSuite) TestResultWords_OfEveryStateOfAVersion() {
	this.setupForResultWords()

	checkout := map[string]resultWords{
		"production": {"Blocked", resultWordsBlocked}, "staging": {"Not checked yet", ""}, "qa": {"Decommissioned", ""},
	}
	payments := map[string]resultWords{
		"production": {"Deployed", ""}, "staging": {"Can deploy", ""}, "qa": {"Not checked yet", ""},
	}

	var compatibility struct {
		Rows []struct {
			Participant string            `json:"participant"`
			Cells       []resultWordsBody `json:"cells"`
		} `json:"rows"`
	}
	this.getForResultWords("/api/show-compatibility?tab=all", &compatibility)
	rows := map[string]map[string]resultWords{}
	for _, row := range compatibility.Rows {
		rows[row.Participant] = this.wordsByEnvironment(row.Cells)
	}
	this.Equal(checkout, rows["checkout"])
	this.Equal(payments, rows["payments"])

	for participant, expected := range map[string]map[string]resultWords{"checkout": checkout, "payments": payments} {
		var overview struct {
			States []resultWordsBody `json:"states"`
		}
		this.getForResultWords("/api/show-participant-overview?name="+participant, &overview)
		this.Equal(expected, this.wordsByEnvironment(overview.States), participant)
	}

	for _, version := range []struct {
		participant, version string
		expected             map[string]resultWords
	}{
		{"checkout", "2.0", checkout},
		{"payments", "1.0", payments},
		{"payments", "0.9", map[string]resultWords{"production": {"Not deployed", ""}, "staging": {"Not checked yet", ""}, "qa": {"Not checked yet", ""}}},
	} {
		var shown struct {
			States []resultWordsBody `json:"states"`
		}
		this.getForResultWords("/api/show-contract-version?name="+version.participant+"&version="+url.QueryEscape(version.version), &shown)
		this.Equal(version.expected, this.wordsByEnvironment(shown.States), version.participant+" "+version.version)
	}
}

func (this *IntegrationSuite) TestResultWords_OfEveryListedCheck() {
	this.setupForResultWords()

	blocked, allowed := resultWords{"Blocked", resultWordsBlocked}, resultWords{"Can deploy", ""}
	for path, expected := range map[string]resultWords{
		"/api/list-environment-checks?id=1":             blocked,
		"/api/list-environment-checks?id=2":             allowed,
		"/api/list-participant-checks?name=checkout":    blocked,
		"/api/list-participant-checks?name=payments":    allowed,
		"/api/list-activity?type=checks&environment=1":  blocked,
		"/api/list-activity?type=checks&environment=2":  allowed,
		"/api/list-activity?type=blocked&environment=1": blocked,
	} {
		var listed struct {
			Checks []resultWordsBody `json:"checks"`
			Events []resultWordsBody `json:"events"`
		}
		this.getForResultWords(path, &listed)

		checks := append(listed.Checks, listed.Events...)
		this.Require().Len(checks, 1, path)
		this.Require().NotNil(checks[0].Label, path)
		this.Equal(expected, resultWords{*checks[0].Label, checks[0].Breaking.Text.String()}, path)
	}

	var activity struct {
		Events []resultWordsBody `json:"events"`
	}
	this.getForResultWords("/api/list-activity?type=deployments", &activity)
	this.Require().NotEmpty(activity.Events)
	for _, event := range activity.Events {
		this.Nil(event.Label)
	}
}

func (this *IntegrationSuite) TestResultWords_OfABlockedVersionOfTheOverview() {
	this.setupForResultWords()

	var overview struct {
		Blocked []struct {
			Verdict  phraseJSON `json:"verdict"`
			Breaking struct {
				Text phraseJSON `json:"text"`
			} `json:"breaking"`
		} `json:"blocked"`
	}
	this.getForResultWords("/api/show-overview", &overview)

	this.Require().Len(overview.Blocked, 1)
	this.Equal("checkout 2.0 cannot be deployed to production", overview.Blocked[0].Verdict.String())
	this.Equal(phraseJSON{{"plain": "breaks "}, {"name": "payments"}, {"plain": " · needs "}, {"name": "catalog"}, {"plain": " deployed"}}, overview.Blocked[0].Breaking.Text)
}

func (this *IntegrationSuite) TestResultWords_OfTheCounterpartsOfAnOpenRow() {
	this.setupForResultWords()

	var compatibility struct {
		Rows []struct {
			Participant string `json:"participant"`
			Cells       []struct {
				Report *struct {
					Counterparts []struct {
						Name  string `json:"name"`
						Label string `json:"label"`
					} `json:"counterparts"`
				} `json:"report"`
			} `json:"cells"`
		} `json:"rows"`
	}
	this.getForResultWords("/api/show-compatibility?tab=blocked&open=checkout", &compatibility)

	this.Require().Len(compatibility.Rows, 1)
	report := compatibility.Rows[0].Cells[0].Report
	this.Require().NotNil(report)
	labels := map[string]string{}
	for _, counterpart := range report.Counterparts {
		labels[counterpart.Name] = counterpart.Label
	}
	this.Equal(map[string]string{"payments": "1 break", "catalog": "1 break"}, labels)
}
