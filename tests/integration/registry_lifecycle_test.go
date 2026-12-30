package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const (
	registryLifecycleProvider = `contract: bidirekt
provides:
  rest:
    /payments:
      get:
        responses:
          200: ~
`
	registryLifecycleConsumer = `contract: bidirekt
consumes:
  pay:
    rest:
      /payments:
        get:
          responses:
            200: ~
`
)

type registryLifecycleEvent struct {
	Kind               string  `json:"kind"`
	Participant        string  `json:"participant"`
	CurrentParticipant *string `json:"currentParticipant"`
	PublicationID      *int64  `json:"publicationId"`
	Environment        *struct {
		ID   *int64 `json:"id"`
		Name string `json:"name"`
	} `json:"environment"`
}

func (this *IntegrationSuite) registryLifecyclePost(path, token, body string, expectedStatus int) string {
	status, _, response := this.postWithToken(path, token, body)
	this.Require().Equalf(expectedStatus, status, "POST %s %s: %s", path, body, response)

	return response
}

func (this *IntegrationSuite) registryLifecycleRead(path, token string, answer any) {
	status, _, body := this.getWithToken(path, token)
	this.Require().Equalf(http.StatusOK, status, "GET %s: %s", path, body)
	this.Require().NoError(json.Unmarshal([]byte(body), answer))
}

func (this *IntegrationSuite) TestRegistryLifecycle_DecommissionDeleteAndCreateTheNamesAgain() {
	admin := this.signInToApi(suiteAdminEmail, suiteAdminSecret)
	pipeline := this.writerToken
	const (
		payInQA = `{"participant":"pay","version":"1.0.0","environment":"qa"}`
		webInQA = `{"participant":"web","version":"1.0.0","environment":"qa"}`
	)

	this.registryLifecyclePost("/api/environments", pipeline, `{"environment":"qa"}`, http.StatusOK)
	for participant, content := range map[string]string{"pay": registryLifecycleProvider, "web": registryLifecycleConsumer} {
		this.registryLifecyclePost("/api/participants", pipeline, `{"participant":"`+participant+`"}`, http.StatusOK)
		this.registryLifecyclePost("/api/contracts", pipeline, this.publishBody(participant, "1.0.0", contractFragment{"contract.yaml", content}), http.StatusOK)
	}
	for _, deployed := range []string{payInQA, webInQA} {
		this.registryLifecyclePost("/api/can-i-deploy", pipeline, deployed, http.StatusOK)
		this.registryLifecyclePost("/api/deployments", pipeline, deployed, http.StatusOK)
	}

	this.registryLifecyclePost("/api/delete-participant", admin, `{"participant":"pay"}`, http.StatusConflict)
	this.registryLifecyclePost("/api/delete-environment", admin, `{"id":1}`, http.StatusConflict)

	this.registryLifecyclePost("/api/decommission-participant", admin, `{"participant":"pay","environmentId":1}`, http.StatusOK)
	stillConsumed := this.registryLifecyclePost("/api/delete-participant", admin, `{"participant":"pay"}`, http.StatusConflict)
	this.Contains(stillConsumed, `"runningIn":[]`)
	this.Contains(stillConsumed, `"web"`)

	this.registryLifecyclePost("/api/decommission-participant", admin, `{"participant":"web","environmentId":1}`, http.StatusOK)
	this.registryLifecyclePost("/api/delete-participant", admin, `{"participant":"pay"}`, http.StatusOK)
	this.registryLifecyclePost("/api/delete-environment", admin, `{"id":1}`, http.StatusOK)

	this.registryLifecyclePost("/api/participants", pipeline, `{"participant":"pay"}`, http.StatusOK)
	this.registryLifecyclePost("/api/environments", pipeline, `{"environment":"qa"}`, http.StatusOK)

	this.Run("the new ones have no history", func() {
		var environment struct {
			Environment struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"environment"`
			Deployments int `json:"deployments"`
			Checks      int `json:"checks"`
		}
		this.registryLifecycleRead("/api/show-environment-deletion?id=2", admin, &environment)
		this.Equal("qa", environment.Environment.Name)
		this.Zero(environment.Deployments)
		this.Zero(environment.Checks)

		var participant struct {
			Versions    int `json:"versions"`
			Deployments int `json:"deployments"`
			Checks      int `json:"checks"`
		}
		this.registryLifecycleRead("/api/show-participant-deletion?participant=pay", admin, &participant)
		this.Zero(participant.Versions)
		this.Zero(participant.Deployments)
		this.Zero(participant.Checks)

		for _, path := range []string{
			"/api/list-environment-deployments?id=2",
			"/api/list-environment-checks?id=2",
			"/api/show-participant-versions?name=pay",
			"/api/list-participant-deployments?name=pay",
			"/api/list-participant-checks?name=pay",
		} {
			answer := struct {
				Total *int `json:"total"`
			}{}
			this.registryLifecycleRead(path, pipeline, &answer)
			this.Require().NotNil(answer.Total, path)
			this.Zero(*answer.Total, path)
		}
	})

	history := []string{
		"publication pay ", "publication web ",
		"check pay qa", "deployment pay qa", "check web qa", "deployment web qa",
		"participant_decommissioned pay qa", "participant_decommissioned web qa",
		"participant_deleted pay ", "environment_deleted  qa",
	}
	this.Run("Activity shows everything by the old names", func() {
		var activity struct {
			Events []registryLifecycleEvent `json:"events"`
			Total  int                      `json:"total"`
		}
		this.registryLifecycleRead("/api/list-activity", pipeline, &activity)
		this.Equal(len(history), activity.Total)
		shown := make([]string, 0, len(activity.Events))
		for _, event := range activity.Events {
			environment := ""
			if event.Environment != nil {
				environment = event.Environment.Name
				this.Nil(event.Environment.ID, event.Kind)
			}
			if event.Participant == "pay" {
				this.Nil(event.CurrentParticipant, event.Kind)
			}
			shown = append(shown, fmt.Sprintf("%s %s %s", event.Kind, event.Participant, environment))
		}
		this.ElementsMatch(history, shown)
	})

	this.Run("the page of Activity links to nothing that was deleted, nor to the new ones", func() {
		status, _, page := this.getPage("/activity", this.signInAsAdmin())
		this.Require().Equal(http.StatusOK, status)
		this.Equal(5, strings.Count(page, `<span class="name">pay</span>`))
		this.Equal(7, strings.Count(page, `<span class="badge env">qa</span>`))
		this.NotContains(page, `href="/participants/pay`)
		this.NotContains(page, `href="/environments/`)
		this.Contains(page, `<a class="name" href="/participants/web">web</a>`)
	})

	this.Run("the consumer stays refused in the new environment, until it is reactivated from the deleted one", func() {
		refused := `{"message":"web is decommissioned"}`
		publishAgain := this.publishBody("web", "1.1.0", contractFragment{"contract.yaml", registryLifecycleConsumer})
		this.JSONEq(refused, this.registryLifecyclePost("/api/deployments", pipeline, webInQA, http.StatusConflict))
		this.JSONEq(refused, this.registryLifecyclePost("/api/can-i-deploy", pipeline, webInQA, http.StatusConflict))
		this.JSONEq(refused, this.registryLifecyclePost("/api/contracts", pipeline, publishAgain, http.StatusConflict))

		var overview struct {
			Participant struct {
				Decommissioned bool `json:"decommissioned"`
			} `json:"participant"`
			Decommissions []struct {
				ID          int64 `json:"id"`
				Environment struct {
					ID   *int64 `json:"id"`
					Name string `json:"name"`
				} `json:"environment"`
			} `json:"decommissions"`
		}
		this.registryLifecycleRead("/api/show-participant-overview?name=web", pipeline, &overview)
		this.True(overview.Participant.Decommissioned)
		this.Require().Len(overview.Decommissions, 1)
		this.Nil(overview.Decommissions[0].Environment.ID)
		this.Equal("qa", overview.Decommissions[0].Environment.Name)

		this.registryLifecyclePost("/api/reactivate-participant", admin,
			fmt.Sprintf(`{"participant":"web","decommissionId":%d}`, overview.Decommissions[0].ID), http.StatusOK)

		this.registryLifecyclePost("/api/contracts", pipeline, publishAgain, http.StatusOK)
		this.registryLifecyclePost("/api/can-i-deploy", pipeline, webInQA, http.StatusOK)
		this.registryLifecyclePost("/api/deployments", pipeline, webInQA, http.StatusOK)

		var deployments struct {
			Deployments []struct {
				Participant string `json:"participant"`
				Rollback    bool   `json:"rollback"`
			} `json:"deployments"`
		}
		this.registryLifecycleRead("/api/list-environment-deployments?id=2", pipeline, &deployments)
		this.Require().Len(deployments.Deployments, 1)
		this.Equal("web", deployments.Deployments[0].Participant)
		this.False(deployments.Deployments[0].Rollback)
	})
}
