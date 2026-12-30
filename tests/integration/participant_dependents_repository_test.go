package integration_test

import (
	"context"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const (
	dependentsProviderYAML = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: ~
    /orders:
      get:
        responses:
          200: ~
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
`
	dependentsCallerYAML = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets:
        get:
          responses:
            200: ~
      /orders:
        get:
          responses:
            200: ~
`
	dependentsNoLongerCallerYAML = `contract: bidirekt
provides:
  rest:
    /config:
      get:
        responses:
          200: ~
`
)

func (this *IntegrationSuite) mustPostForDependents(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) publishForDependents(participant, version, content string, environments ...string) {
	this.mustPostForDependents("/api/contracts", this.publishBody(participant, version, contractFragment{"contract.yaml", content}))
	for _, environment := range environments {
		this.mustPostForDependents("/api/deployments", `{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
	}
}

func (this *IntegrationSuite) setUpDependents(participants ...string) {
	for _, environment := range []string{"staging", "production"} {
		this.mustPostForDependents("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range append([]string{"petstore_api"}, participants...) {
		this.mustPostForDependents("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.publishForDependents("petstore_api", "1.0.0", dependentsProviderYAML, "production", "staging")
}

func (this *IntegrationSuite) listDependents() []model.ParticipantDependent {
	participant, found := repository.NewParticipantRepository(this.Components.Databases).FindByName(context.Background(), "petstore_api")
	this.Require().True(found)

	return repository.NewParticipantDependentsRepository(this.Components.Databases).ListDependents(context.Background(), participant)
}

func (this *IntegrationSuite) TestListDependents_AConsumerPublishedAndNeverDeployedCounts() {
	this.setUpDependents("petstore_web")
	this.publishForDependents("petstore_web", "1.0.0", dependentsCallerYAML)

	this.Equal([]model.ParticipantDependent{{Name: "petstore_web", Environments: []string{}, NewestPublished: true}}, this.listDependents())
}

func (this *IntegrationSuite) TestListDependents_AConsumerThatCalledItOnlyInAnOlderVersionDoesNotCount() {
	this.setUpDependents("petstore_web")
	this.publishForDependents("petstore_web", "1.0.0", dependentsCallerYAML, "production")
	this.publishForDependents("petstore_web", "2.0.0", dependentsNoLongerCallerYAML, "production")

	this.Empty(this.listDependents())
}

func (this *IntegrationSuite) TestListDependents_ARunningVersionCountsWhenTheNewestNoLongerCallsIt() {
	this.setUpDependents("petstore_web")
	this.publishForDependents("petstore_web", "1.0.0", dependentsCallerYAML, "production", "staging")
	this.publishForDependents("petstore_web", "2.0.0", dependentsNoLongerCallerYAML)

	this.Equal([]model.ParticipantDependent{{Name: "petstore_web", Environments: []string{"staging", "production"}}}, this.listDependents())
}

func (this *IntegrationSuite) TestListDependents_ANewestVersionIsNotReportedWhereAnOlderOneRuns() {
	this.setUpDependents("petstore_web")
	this.publishForDependents("petstore_web", "1.0.0", dependentsNoLongerCallerYAML, "production")
	this.publishForDependents("petstore_web", "2.0.0", dependentsCallerYAML)

	this.Equal([]model.ParticipantDependent{{Name: "petstore_web", Environments: []string{}, NewestPublished: true}}, this.listDependents())
}

func (this *IntegrationSuite) TestListDependents_EachConsumerOnceByNameWithItsEnvironmentsInOrder() {
	this.setUpDependents("petstore_web", "petstore_admin")
	this.publishForDependents("petstore_web", "1.0.0", dependentsCallerYAML, "production", "staging")
	this.publishForDependents("petstore_admin", "1.0.0", dependentsCallerYAML, "production")

	this.Equal([]model.ParticipantDependent{
		{Name: "petstore_admin", Environments: []string{"production"}, NewestPublished: true},
		{Name: "petstore_web", Environments: []string{"staging", "production"}, NewestPublished: true},
	}, this.listDependents())
}

func (this *IntegrationSuite) TestListDependents_LeavesOutTheParticipantItself() {
	this.setUpDependents()

	this.Empty(this.listDependents())
}

func (this *IntegrationSuite) TestListDependents_OneDecommissionedEverywhereDoesNotCountForItsNewestVersion() {
	this.setUpDependents("petstore_web", "petstore_admin")
	this.publishForDependents("petstore_web", "1.0.0", dependentsCallerYAML)
	this.publishForDependents("petstore_admin", "1.0.0", dependentsCallerYAML)
	_, err := this.Pool.Exec(context.Background(), `UPDATE participants SET decommissioned = true WHERE name = 'petstore_web'`)
	this.Require().NoError(err)

	this.Equal([]model.ParticipantDependent{{Name: "petstore_admin", Environments: []string{}, NewestPublished: true}}, this.listDependents())
}
